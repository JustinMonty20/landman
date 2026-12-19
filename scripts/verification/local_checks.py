#!/usr/bin/env python3
"""Opt one Git worktree into local fast checks. Never configures Pi or shared hooks."""

import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys

MARKER = "# managed by Landman local_checks.py\n"


def run(*args, cwd=None, check=True):
    return subprocess.run(args, cwd=cwd, text=True, capture_output=True, check=check)


def git(*args, cwd=None, check=True):
    return run("git", *args, cwd=cwd, check=check)


def setting(*args, cwd):
    result = git("config", *args, cwd=cwd, check=False)
    if result.returncode == 1:
        return None
    if result.returncode:
        raise RuntimeError(result.stderr.strip() or "git config failed")
    return result.stdout.removesuffix("\n")


def safe(value):
    if any(ord(char) < 32 or ord(char) == 127 for char in value):
        raise RuntimeError("paths and environment values must not contain control characters")
    return value


def unit_quote(value, executable=False):
    # systemd expands % specifiers in every directive and $ variables in ExecStart.
    value = safe(value).replace("%", "%%")
    if executable:
        value = value.replace("$", "$$")
    return '"' + value.replace("\\", "\\\\").replace('"', '\\"') + '"'


def context():
    root = Path(safe(git("rev-parse", "--show-toplevel").stdout.removesuffix("\n"))).resolve()
    gitdir = Path(safe(git("rev-parse", "--absolute-git-dir", cwd=root).stdout.removesuffix("\n"))).resolve()
    safe(str(root))
    digest = hashlib.sha256(os.fsencode(root)).hexdigest()[:20]
    config = Path(os.environ.get("XDG_CONFIG_HOME", str(Path.home() / ".config"))).expanduser()
    if not config.is_absolute():
        raise RuntimeError("XDG_CONFIG_HOME must be absolute")
    unit = config / "systemd" / "user" / f"landman-local-checks-{digest}.service"
    hooks = gitdir / "landman-local-checks-hooks"
    return root, hooks, unit


def hook_text(managed=False):
    # Load the selector and its imports from the same index as the commit.
    # Git can copy config.worktree, including a sibling's hooksPath, to a new worktree.
    guard = """dir=$(git rev-parse --absolute-git-dir)
if [ "$0" != "$dir/landman-local-checks-hooks/pre-commit" ]; then exit 0; fi
node "$dir/landman-guard.mjs" --check
""" if managed else ""
    return "#!/bin/sh\n" + MARKER + "set -eu\n" + guard + """root=$(git rev-parse --show-toplevel)
cd "$root"
tree=$(git write-tree)
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
mkdir -p "$tmp/scripts/verification" "$tmp/.pi/extensions/path-verification"
for file in scripts/verification/paths.mjs .pi/extensions/path-verification/changes.ts .pi/extensions/path-verification/rules.ts; do
    git show "$tree:$file" > "$tmp/$file"
done
node "$tmp/scripts/verification/paths.mjs" --staged "$tree"
"""


def directory_value(root):
    # WorkingDirectory takes a literal path. Quotes and escape sequences are literal too.
    path = safe(str(root))
    if path.endswith((" ", "\\")):
        raise RuntimeError("worktree name cannot end in a space or backslash")
    return path.replace("%", "%%")


def unit_text(root, guard=None):
    node = shutil.which("node")
    if not node:
        raise RuntimeError("node is required on PATH")
    node = str(Path(node).resolve())
    path = os.pathsep.join(os.path.abspath(part or ".") for part in os.environ.get("PATH", "").split(os.pathsep))
    return (MARKER + "[Unit]\nDescription=Landman fast checks for this worktree\n"
            "[Service]\nType=simple\nWorkingDirectory=" + directory_value(root) + "\n"
            "Environment=" + unit_quote("PATH=" + path) + "\n"
            "ExecStart=" + unit_quote(node, executable=True) + " " +
            unit_quote(str(guard or root / "scripts/verification/paths.mjs"), executable=True) +
            (" --managed-watch" if guard else " --watch") + "\nRestart=on-failure\n"
            "[Install]\nWantedBy=default.target\n")


def owned(path, expected=None):
    if path.is_symlink():
        return False
    try:
        content = path.read_bytes()
    except FileNotFoundError:
        return False
    return content.startswith(MARKER.encode()) if expected is None else content == expected.encode()


def atomic_write(path, content, mode):
    path.parent.mkdir(parents=True, exist_ok=True)
    temp = path.with_name(path.name + f".tmp-{os.getpid()}")
    try:
        with temp.open("xb") as stream:
            stream.write(content.encode())
        temp.chmod(mode)
        temp.replace(path)
    finally:
        temp.unlink(missing_ok=True)


def systemctl(*args):
    result = run("systemctl", "--user", *args, check=False)
    if result.returncode:
        raise RuntimeError(f"systemctl --user {' '.join(args)}: {result.stderr.strip() or result.stdout.strip()}")
    return result.stdout.strip()


def installed_hook(root, hooks):
    if setting("--local", "--get", "extensions.worktreeConfig", cwd=root) != "true":
        return False
    value = setting("--worktree", "--get", "core.hooksPath", cwd=root)
    return value == str(hooks)


def inspect(root, hooks, unit, *, repair=False):
    hook = hooks / "pre-commit"
    configured = installed_hook(root, hooks)
    known = owned(hook, hook_text()) or owned(hook, hook_text(True))
    if hook.is_symlink():
        raise RuntimeError(f"refusing symlinked hook: {hook}")
    if configured and not known and not (repair and not hook.exists()):
        raise RuntimeError(f"configured hook was changed or removed: {hook}")
    if unit.exists() and not owned(unit):
        raise RuntimeError(f"refusing to replace unmanaged unit: {unit}")
    if hook.exists() and not known:
        raise RuntimeError(f"refusing to replace existing hook: {hook}")
    if hooks.is_symlink():
        raise RuntimeError(f"refusing symlinked hook directory: {hooks}")
    if hooks.exists() and any(p.name != "pre-commit" for p in hooks.iterdir()):
        raise RuntimeError(f"refusing to modify hook directory with other files: {hooks}")
    return configured


def inherited_hook(root, value):
    if not value or setting("--worktree", "--get", "core.hooksPath", cwd=root) != value:
        return False
    common = Path(git("rev-parse", "--path-format=absolute", "--git-common-dir", cwd=root).stdout.rstrip())
    path = Path(value)
    if path.name != "landman-local-checks-hooks" or path.is_symlink():
        return False
    if path.parent != common and path.parent.parent != common / "worktrees":
        return False
    return owned(path / "pre-commit", hook_text(True))


def install(root, hooks, unit, managed=False):
    old_extension = setting("--local", "--get", "extensions.worktreeConfig", cwd=root)
    if old_extension not in (None, "true"):
        raise RuntimeError("extensions.worktreeConfig is disabled; cannot install worktree-only hook")
    if old_extension is None:
        worktree = setting("--local", "--get", "core.worktree", cwd=root)
        bare = setting("--local", "--bool", "--get", "core.bare", cwd=root)
        if worktree is not None or bare == "true":
            raise RuntimeError("shared Git core.worktree or core.bare=true is incompatible with worktreeConfig")
    configured = inspect(root, hooks, unit, repair=managed)
    effective = setting("--get", "core.hooksPath", cwd=root)
    inherited = old_extension == "true" and not configured and managed and inherited_hook(root, effective)
    if effective is not None and not configured and not inherited:
        raise RuntimeError("core.hooksPath is already configured; refusing to replace existing hooks")
    if not configured:
        common = git("rev-parse", "--path-format=absolute", "--git-common-dir", cwd=root)
        default_hooks = Path(common.stdout.removesuffix("\n")) / "hooks"
        if default_hooks.is_symlink():
            raise RuntimeError(f"refusing symlinked default hook directory: {default_hooks}")
        if default_hooks.exists() and any(p.is_file() and os.access(p, os.X_OK) and not p.name.endswith(".sample")
                                          for p in default_hooks.iterdir()):
            raise RuntimeError(f"existing executable default Git hooks would be hidden: {default_hooks}")
    if old_extension == "true" and not configured and not inherited and setting("--worktree", "--get", "core.hooksPath", cwd=root) is not None:
        raise RuntimeError("another worktree hook path is configured")
    if not (root / "scripts/verification/paths.mjs").is_file():
        raise RuntimeError("scripts/verification/paths.mjs is missing")
    guard = hooks.parent / "landman-guard.mjs" if managed else None
    if guard:
        run("node", str(guard), "--check", cwd=root)
    desired_unit = unit_text(root, guard)
    hook = hooks / "pre-commit"
    if hook.exists() and not owned(hook, hook_text(managed)):
        raise RuntimeError("remove the previous local checks before changing the installation mode")
    if unit.exists() and not owned(unit, desired_unit):
        raise RuntimeError(f"unit differs from this installation; refusing to overwrite: {unit}")
    made_hook = not hook.exists()
    made_unit = not unit.exists()
    extension_changed = False
    config_changed = False
    try:
        # Enable per-worktree config before writing hooksPath; common hooks stay untouched.
        if old_extension is None:
            git("config", "--local", "extensions.worktreeConfig", "true", cwd=root)
            extension_changed = True
        if made_hook or (managed and not os.access(hook, os.X_OK)):
            atomic_write(hook, hook_text(managed), 0o755)
        if made_unit:
            atomic_write(unit, desired_unit, 0o644)
        if not configured:
            git("config", "--worktree", "core.hooksPath", str(hooks), cwd=root)
            config_changed = True
        systemctl("daemon-reload")
        systemctl("enable", "--now", unit.name)
        if guard:
            systemctl("restart", unit.name)
            systemctl("is-active", unit.name)
    except Exception:
        if made_unit:
            # An unsuccessful enable can leave an enabled or running unit behind.
            try:
                systemctl("disable", "--now", unit.name)
            except Exception:
                pass
        if config_changed:
            if inherited:
                git("config", "--worktree", "core.hooksPath", effective, cwd=root)
            else:
                git("config", "--worktree", "--unset", "core.hooksPath", cwd=root)
        if made_hook:
            hook.unlink(missing_ok=True)
            hooks.rmdir()
        if made_unit:
            unit.unlink(missing_ok=True)
            try:
                systemctl("daemon-reload")
            except Exception:
                pass
        if extension_changed:
            git("config", "--local", "--unset", "extensions.worktreeConfig", cwd=root)
        raise
    print(f"Installed for {root}: {unit.name}")


def remove(root, hooks, unit):
    configured = inspect(root, hooks, unit)
    hook = hooks / "pre-commit"
    if not configured and not owned(unit) and not hook.exists():
        print("Not installed")
        return
    if not configured and hook.exists():
        raise RuntimeError("hook exists without worktree configuration; refusing to remove it")
    if unit.exists():
        systemctl("disable", "--now", unit.name)
    if configured:
        git("config", "--worktree", "--unset", "core.hooksPath", cwd=root)
    if hook.exists():
        hook.unlink()
        hooks.rmdir()
    if unit.exists():
        unit.unlink()
        systemctl("daemon-reload")
    print(f"Removed local checks for {root}")


def status(root, hooks, unit):
    configured = inspect(root, hooks, unit)
    print(f"Worktree: {root}")
    print(f"Pre-commit: {'installed' if configured else 'not installed'}")
    print(f"Unit: {'installed' if owned(unit) else 'not installed'} ({unit})")
    if owned(unit):
        for state in ("is-enabled", "is-active"):
            result = run("systemctl", "--user", state, unit.name, check=False)
            print(f"{state}: {result.stdout.strip() or result.stderr.strip()}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=("install", "status", "remove"))
    parser.add_argument("--managed", action="store_true", help="require an approved Pi project gate")
    args = parser.parse_args()
    try:
        root, hooks, unit = context()
        if args.command == "install":
            install(root, hooks, unit, args.managed)
        else:
            {"status": status, "remove": remove}[args.command](root, hooks, unit)
    except (OSError, subprocess.CalledProcessError, RuntimeError) as exc:
        print(f"local checks: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
