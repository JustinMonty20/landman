"""Apply the current Go error checks to both sides of the PR."""

import argparse
from collections import Counter
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile

from lint import LintError, git_bytes, identity, normalize_path, run, tracked

HERE = Path(__file__).resolve().parent
CONFIG = HERE / "standards.yml"
REQUIRED = {
    "bodyclose", "contextcheck", "err113", "errcheck", "errorlint", "noctx",
    "rowserrcheck", "sloglint", "sqlclosecheck", "wrapcheck",
}
ADVISORY = {"err113", "wrapcheck"}


def standard_findings(root, files):
    # ./... includes installed UI dependencies and omits the hidden verification CLI.
    packages = sorted({"./" + str(Path(p).parent) for p in files
                       if p.endswith(".go") and not {"testdata", "vendor"}.intersection(Path(p).parts)})
    if not packages:
        raise LintError("no Go packages found")
    output = run([
        "golangci-lint", "run", "--config", str(CONFIG), "--build-tags", "postgres",
        "--issues-exit-code=0", *packages,
    ], root)
    report = json.loads(output)
    enabled = {item["Name"] for item in report["Report"]["Linters"] if item.get("Enabled") is True}
    if missing := REQUIRED - enabled:
        raise LintError(f"disabled Go checks: {sorted(missing)}")
    issues = report["Issues"]
    if issues is not None and not isinstance(issues, list):
        raise LintError("invalid golangci-lint issue list")
    for issue in issues or []:
        rule = issue["FromLinter"]
        pos = issue["Pos"]
        if rule not in REQUIRED:
            raise LintError(f"{rule}: {pos['Filename']}:{pos['Line']}: {issue['Text']}")
        yield pos["Filename"], pos["Line"], rule, issue["Text"]


def verify_analyzers(probe):
    # A valid report alone does not prove that an analyzer detects its example.
    probe.mkdir()
    for name in ("go.mod", "go.sum"):
        (probe / name).write_bytes((HERE.parents[1] / name).read_bytes())
    sources = ["errors.go", "pgx.go"]
    for name in sources:
        (probe / name).write_bytes((HERE / "testdata" / name).read_bytes())
    findings = list(standard_findings(probe, sources))
    for name in sources:
        if not any(path == name and rule == "rowserrcheck" for path, _, rule, _ in findings):
            raise LintError(f"missing rows.Err() diagnostic in {name}")
    detected = {rule for _, _, rule, _ in findings}
    if missing := REQUIRED - detected:
        raise LintError(f"Go analyzers missed the known errors: {sorted(missing)}")


def domain_findings(root, checker, files):
    files = [p for p in files if p.startswith(("cmd/", "internal/"))
             and p.endswith(".go") and not p.endswith("_test.go")]
    if not files:
        raise LintError("no Landman Go sources found")
    issues = json.loads(run([str(checker), *files], root))
    if not isinstance(issues, list):
        raise LintError("invalid Landman issue list")
    for issue in issues:
        yield issue["path"], issue["line"], issue["rule"], issue["message"]


def scan(root, checker):
    files = tracked(root)
    for tool, findings in (("go", standard_findings(root, files)),
                           ("landman", domain_findings(root, checker, files))):
        for path, line, rule, message in findings:
            path = normalize_path(path, root)
            if not isinstance(line, int) or line < 1 or not rule or not message:
                raise LintError(f"invalid {tool} diagnostic at {path}")
            key = identity(tool, path, rule, message, root, line)
            if not key[-1]:
                raise LintError(f"missing {tool} source at {path}:{line}")
            yield key, line


def fingerprint(key):
    return hashlib.sha256(json.dumps(key).encode()).hexdigest()


def baseline(root, temp, commit, checker, cache):
    # Only the interactive watcher can reuse a base. Never save source lines.
    if cache and cache.exists():
        saved = json.loads(cache.read_text())
        if saved["commit"] == commit:
            return Counter(saved["counts"])
    verify_analyzers(temp / "probe")
    base = temp / "base"
    with tarfile.open(fileobj=io.BytesIO(git_bytes(root, "archive", commit))) as archive:
        archive.extractall(base, filter="data")
    counts = Counter(fingerprint(key) for key, _ in scan(base, checker))
    if cache:
        cache.write_text(json.dumps({"commit": commit, "counts": counts}))
    return counts


def compare(root, remaining, checker):
    existing = remaining.total()
    errors = advice = 0
    for key, line in scan(root, checker):
        digest = fingerprint(key)
        if remaining[digest]:
            remaining[digest] -= 1
            continue
        tool, path, rule, message, _ = key
        advisory = tool == "go" and rule in ADVISORY
        if advisory:
            advice += 1
        else:
            errors += 1
        print(f"{path}:{line}: {'advice' if advisory else 'error'} [{rule}] {message}")
    print(f"Go standards: {errors} new errors, {advice} new suggestions, "
          f"{existing - remaining.total()} unchanged, {remaining.total()} removed")
    return int(errors != 0)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True)
    parser.add_argument("--watch-cache", type=Path, help="private baseline for one watch process")
    args = parser.parse_args()
    root = Path.cwd()
    try:
        commit = run(["git", "rev-parse", "--verify", "--end-of-options", args.base + "^{commit}"], root).strip()
        run(["git", "merge-base", "--is-ancestor", commit, "HEAD"], root)
        with tempfile.TemporaryDirectory(prefix="landman-standards-") as temp:
            checker = Path(temp) / "landmancheck"
            run(["go", "build", "-o", str(checker), "./scripts/verification/landmancheck"], root)
            remaining = baseline(root, Path(temp), commit, checker, args.watch_cache)
            return compare(root, remaining, checker)
    except (LintError, OSError, ValueError, KeyError, TypeError, tarfile.TarError, subprocess.SubprocessError) as exc:
        print(f"Go standards: scan failed: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
