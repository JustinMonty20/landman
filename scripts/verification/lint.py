#!/usr/bin/env python3
"""Compare lint findings with an explicit, immutable Git base; compare each diagnostic separately.

CI: python3 scripts/verification/lint.py --base origin/main
Local: python3 scripts/verification/lint.py --base origin/main --fast
Install pinned tools below on PATH first. A missing/broken scanner is an error, not a clean scan.
"""

import argparse
from collections import Counter
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile

# CI must install these exact releases. Tool flags, this file, and config are protected
# against edits relative to --base after this script first lands on the base branch.
PINS = {
    "actionlint": "1.7.7", "shellcheck": "0.10.0", "errcheck": "1.30.0",
    "gosec": "2.30.0", "govulncheck": "1.11.0", "zizmor": "1.6.0",
}
FAST = ("actionlint", "shellcheck", "zizmor")
FULL = FAST + ("errcheck", "gosec", "govulncheck")
SUPPRESSION = re.compile(r"(?:shellcheck\s+disable|actionlint:|zizmor:\s*ignore|#\s*nosec\b|//\s*nosec\b|\bnolint\b|gosec:\s*ignore)", re.I)
CONFIG = re.compile(r"(?:^|/)(?:\.shellcheckrc|\.actionlint\.ya?ml|zizmor\.ya?ml|\.golangci\.ya?ml|errcheck_excludes\.txt)$")


class LintError(Exception):
    pass


def run(args, cwd, ok=(0,)):
    try:
        proc = subprocess.run(args, cwd=cwd, text=True, capture_output=True, timeout=600)
    except (OSError, subprocess.TimeoutExpired) as exc:
        raise LintError(f"{' '.join(args)}: {exc}") from exc
    if proc.returncode not in ok:
        raise LintError(f"{' '.join(args)} failed ({proc.returncode}): {(proc.stderr + proc.stdout)[-2000:]}")
    return proc.stdout


def tracked(root):
    if not (root / ".git").exists():
        return sorted(str(path.relative_to(root)) for path in root.rglob("*") if path.is_file())
    names = run(["git", "ls-files", "-z", "--cached", "--others", "--exclude-standard"], root)
    return [p for p in names.split("\0") if p and (root / p).is_file()]


def go_packages(files):
    # Explicit directories include hidden tools without recursing into fixtures.
    packages = sorted({"./" + str(Path(p).parent) for p in files
                       if p.endswith(".go") and not {"testdata", "vendor"}.intersection(Path(p).parts)})
    if not packages:
        raise LintError("no Go packages found")
    return packages


def source_snapshot(root, dest):
    # Go loads every sibling in a package. Directory arguments alone do not exclude ignored files.
    dest.mkdir()
    for path in tracked(root):
        source = root / path
        if source.resolve(strict=True) != source:
            raise LintError(f"cannot snapshot a symbolic link: {path}")
        target = dest / path
        target.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(source, target)
    return dest


def git_bytes(root, *args):
    p = subprocess.run(["git", *args], cwd=root, capture_output=True)
    if p.returncode:
        raise LintError(f"git {' '.join(args)}: {p.stderr.decode(errors='replace')}")
    return p.stdout


def normalize_path(path, root):
    path = str(path).removeprefix("./")
    if os.path.isabs(path):
        path = os.path.relpath(path, root)
    if path == ".." or path.startswith("../"):
        raise LintError(f"scanner reported outside repository: {path}")
    return path.replace(os.sep, "/")


def identity(tool, path, rule, text, root, line=None):
    """Content-based anchor survives shifts in line number; rule/message distinguish issues."""
    path = normalize_path(path, root)
    anchor = ""
    if line is not None:
        source = root / path
        if source.is_file():
            lines = source.read_text(errors="replace").splitlines()
            if 0 < int(line) <= len(lines):
                anchor = " ".join(lines[int(line) - 1].split())
    return (tool, path, str(rule), str(text).strip(), anchor)


def parse(tool, output, root):
    found = []
    if tool in ("actionlint", "errcheck"):
        for row in output.splitlines():
            if not row.strip():
                continue
            match = re.match(r"^(.+?):(\d+):(\d+):\s*(.+)$", row)
            if not match:
                raise LintError(f"unrecognized {tool} output: {row[:200]}")
            path, line, _, message = match.groups()
            found.append(identity(tool, path, "diagnostic", message, root, line))
    elif tool == "govulncheck":
        if not output.strip():
            raise LintError("govulncheck returned no JSON/config; scan may have been skipped")
        messages = []
        decoder = json.JSONDecoder()
        remaining = output.strip()
        while remaining:
            item, length = decoder.raw_decode(remaining)
            messages.append(item)
            remaining = remaining[length:].lstrip()
        if not any("config" in item for item in messages):
            raise LintError("govulncheck emitted no config event")
        for item in messages:
            if "finding" not in item:
                continue
            finding = item["finding"]
            trace = finding.get("trace") or []
            if not finding.get("osv") or not trace:
                raise LintError("malformed govulncheck finding")
            frame = trace[0]
            # Ignore provisional module/package events when the same advisory has a
            # symbol trace. Only called symbols are actionable for source scans.
            if not frame.get("function"):
                continue
            found.append((tool, frame.get("module", ""), finding["osv"],
                       frame.get("package", ""), frame.get("receiver", "") + frame["function"]))
    else:
        doc = json.loads(output)
        if tool == "shellcheck":
            items = doc["comments"]
            for item in items:
                found.append(identity(tool, item["file"], item["code"], item["message"], root, item["line"]))
        elif tool == "gosec":
            errors = doc.get("Golang errors") or doc.get("errors")
            if errors:
                raise LintError(f"gosec scan errors: {str(errors)[:1000]}")
            for item in doc["Issues"] or []:
                found.append(identity(tool, item["file"], item["rule_id"], item["details"], root,
                                   str(item["line"]).split("-")[0]))
        elif tool == "zizmor":
            if not isinstance(doc, list):
                raise LintError("zizmor output must be a JSON array")
            for item in doc:
                if item.get("ignored"):
                    continue
                locations = item["locations"]
                if not locations:
                    raise LintError("zizmor finding missing location")
                loc = locations[0]
                key = loc["symbolic"]["key"]["Local"]
                path = key.get("verbatim_path", key.get("given_path"))
                if not path:
                    raise LintError("zizmor finding missing path")
                route = loc["symbolic"].get("route", {})
                found.append((tool, normalize_path(path, root), item["ident"],
                           json.dumps(route, sort_keys=True)))
    return found


def scan(root, tools):
    files = tracked(root)
    workflows = [p for p in files if p.startswith(".github/workflows/") and p.endswith((".yml", ".yaml"))]
    shells = [p for p in files if p.endswith(".sh")]
    packages = go_packages(files) if tools != FAST else []
    commands = {
        "actionlint": ["actionlint", "-oneline", "-no-color", *workflows],
        "shellcheck": ["shellcheck", "--format=json1", *shells],
        "zizmor": ["zizmor", "--format=json-v1", *workflows],
        "errcheck": ["errcheck", *packages],
        "gosec": ["gosec", "-fmt=json", *packages],
        "govulncheck": ["govulncheck", "-json", *packages],
    }
    findings = Counter()
    for tool in tools:
        if not shutil.which(tool):
            raise LintError(f"missing {tool} (pin {PINS[tool]}); no scanners may be skipped")
        if tool in FAST and not (workflows if tool != "shellcheck" else shells):
            raise LintError(f"no tracked input files for {tool}")
        print(f"{tool}: scanning {root}", flush=True)
        output = run(commands[tool], root, ok=(0,) if tool == "govulncheck" else (0, 1))
        findings.update(parse(tool, output, root))
    return findings


RELAXED = re.compile(r"continue-on-error\s*:\s*(?!false\b)\S|\|\|\s*(?:true|:)\s*(?:$|[#;])|--exit-zero\b")
UI_SUPPRESSION = re.compile(r"@ts-(?:ignore|nocheck)|eslint-disable|stylelint-disable|svelte-ignore|\btest\.(?:skip|fixme|only)\(")


def suppressions(root):
    found = Counter()
    for path in tracked(root):
        target = root / path
        if not path.endswith((".go", ".sh", ".yml", ".yaml", ".ts", ".js", ".mjs", ".svelte", ".css")):
            continue
        for line in target.read_text(encoding="utf-8").splitlines():
            relaxed = path.endswith((".sh", ".yml", ".yaml")) and RELAXED.search(line)
            if relaxed or SUPPRESSION.search(line) or (path.startswith("ui/") and UI_SUPPRESSION.search(line)):
                found[path, " ".join(line.split())] += 1
    return found


def approved_lint_update(old, new):
    # Only the original policy can transition to this exact Git-aware revision.
    previous = "d654ac236c2447530cd1491cbf1620063d140b876068a9c7e55b64dd34d90ee6"
    approved = b"62ae22e67c4f0d19976a6e5418aa068b9b9c4180b2e1bda1b278f8bcf344e1ca"
    if new is None or hashlib.sha256(old).hexdigest() != previous:
        return False
    # Zero only the embedded digest field to avoid hashing its own value.
    return (new.count(approved) == 1 and
            hashlib.sha256(new.replace(approved, b"0" * 64)).hexdigest().encode() == approved)


def guard(root, base):
    old_files = set(tracked(base))
    new_files = set(tracked(root))
    for path in old_files | new_files:
        policy = path in {"scripts/verification/lint.py", "ui/scripts/check-types.mjs",
                          "ui/eslint.config.js", "ui/stylelint.config.js", "ui/tsconfig.lint.json"}
        if policy or CONFIG.search(path):
            old = (base / path).read_bytes() if path in old_files else None
            new = (root / path).read_bytes() if path in new_files else None
            if old != new and (old is not None or not policy):
                if path == "scripts/verification/lint.py" and approved_lint_update(old, new):
                    continue
                raise LintError(f"protected lint policy changed versus explicit base: {path}")
    additions = suppressions(root) - suppressions(base)
    if additions:
        raise LintError(f"new suppression versus base: {sorted(additions)[:5]}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True, help="explicit base commit/ref, e.g. origin/main")
    parser.add_argument("--fast", action="store_true", help="local workflow and shell checks only")
    args = parser.parse_args()
    try:
        root = Path(run(["git", "rev-parse", "--show-toplevel"], Path.cwd()).strip()).resolve()
        if args.base.startswith("-"):
            raise LintError("base must be a Git commit/ref, not an option")
        ref = run(["git", "rev-parse", "--verify", args.base + "^{commit}"], root).strip()
        run(["git", "merge-base", "--is-ancestor", ref, "HEAD"], root)
        with tempfile.TemporaryDirectory(prefix="landman-lint-base-") as tmp:
            base = Path(tmp) / "base"
            data = git_bytes(root, "archive", "--format=tar", ref)
            with tarfile.open(fileobj=io.BytesIO(data)) as archive:
                archive.extractall(base, filter="data")
            # The archive contains exactly the files tracked at the explicit base.
            guard(root, base)
            tools = FAST if args.fast else FULL
            before = scan(base, tools)
            current = root if args.fast else source_snapshot(root, Path(tmp) / "current")
            after = scan(current, tools)
            introduced = sorted(after - before)
            for item in introduced:
                print("NEW", json.dumps(item))
            print(f"lint: {'FAIL' if introduced else 'PASS'} ({len(introduced)} new identities; {after.total()} current, {before.total()} base)")
            return 1 if introduced else 0
    except (LintError, OSError, ValueError, KeyError, TypeError, json.JSONDecodeError) as exc:
        print(f"lint: ERROR: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
