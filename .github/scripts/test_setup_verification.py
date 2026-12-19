"""Exercise worktree setup without downloads, user configuration, or live services."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "scripts/verification/setup.sh"
TOOLS = {"actionlint", "errcheck", "golangci-lint", "gosec", "govulncheck", "goose",
         "shellcheck", "zizmor"}


class SetupTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory(prefix="setup fixture ")
        self.addCleanup(temp.cleanup)
        self.base = Path(temp.name)
        self.bin = self.base / ".local/bin"
        self.bin.mkdir(parents=True)
        self.script = self.base / "repo/scripts/verification/setup.sh"
        self.script.parent.mkdir(parents=True)
        shutil.copy(SCRIPT, self.script)
        (self.base / "repo/ui/node_modules/.bin").mkdir(parents=True)
        fake = self.base / "commands"
        fake.mkdir()
        sibling = self.base / "other-worktree"
        (sibling / "ui").mkdir(parents=True)
        self.env = {"HOME": str(self.base), "PATH": f"{fake}:{self.bin}", "CDPATH": str(sibling)}
        for tool in ("bash", "dirname", "ln", "mkdir", "mktemp", "rm"):
            (fake / tool).symlink_to(shutil.which(tool))
        stub = fake / "stub"
        stub.write_text("""#!/bin/bash
set -eu
name=${0##*/}
echo "$name $*" >> "$HOME/events"
if [[ $name == "$FAIL" ]]; then exit 17; fi
case "$name" in
    go)
        package=${2%@*}
        dest=$GOBIN/${package##*/}
        ;;
    uv)
        dest=$6/bin/${7%%[=-]*}
        ;;
    playwright)
        [[ $PLAYWRIGHT_BROWSERS_PATH == 0 && $PWD == "$HOME/repo/ui" ]]
        exit ;;
    *) exit 0 ;;
esac
mkdir -p "${dest%/*}"
ln -s "$HOME/commands/stub" "$dest"
""")
        stub.chmod(0o755)
        for tool in ("git", "go", "make", "node", "npm", "python3", "systemctl", "uv"):
            (fake / tool).symlink_to(stub)
        (self.base / "repo/ui/node_modules/.bin/playwright").symlink_to(stub)

    def setup_result(self, fail=""):
        result = subprocess.run([self.script], cwd=self.base, env=dict(self.env, FAIL=fail),
                                text=True, capture_output=True)
        self.assertEqual(result.returncode, 17 if fail else 0, result.stderr)
        return result.stdout, (self.base / "events").read_text()

    def test_install_and_repeat(self):
        output, events = self.setup_result()
        self.assertEqual({p.name for p in self.bin.iterdir()}, TOOLS)
        self.assertIn("npm ci --include=dev\nplaywright install chromium\n"
                      "python3 scripts/verification/local_checks.py install\n"
                      "python3 scripts/verification/local_checks.py status", events)
        self.assertIn("/verify-trust\n/verify-auto on", output)
        self.assertNotIn("verify-trust", events)
        _, repeated = self.setup_result()
        self.assertNotIn("go install", repeated[len(events):])
        self.assertNotIn("uv pip", repeated[len(events):])

    def test_failure_stops_setup_and_preserves_exit_code(self):
        for command in ("systemctl", "node", "go", "uv", "npm", "playwright", "python3"):
            with self.subTest(command=command):
                output, events = self.setup_result(command)
                self.assertNotIn("/verify-auto", output)
                if command != "python3":
                    self.assertNotIn("local_checks.py install", events)
                self.assertNotIn("local_checks.py status", events)
                self.assertFalse(list(self.bin.glob(".landman-setup.*")))
