#!/usr/bin/env python3
"""Disposable Git repositories and a fake systemctl; never touch real user units."""

import os
import shutil
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SOURCE = Path(__file__).resolve().parents[2] / "scripts/verification/local_checks.py"


class LocalChecksTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(prefix="local checks $% '")
        self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name)
        self.repo = self.base / "repo with spaces $%"
        self.repo.mkdir()
        self.git("init", "-q", cwd=self.repo)
        self.git("config", "user.email", "local@example.test", cwd=self.repo)
        self.git("config", "user.name", "Local", cwd=self.repo)
        (self.repo / "scripts/verification").mkdir(parents=True)
        (self.repo / "scripts/verification/paths.mjs").write_text("process.exit(23);\n")
        policy = self.repo / ".pi/extensions/path-verification"
        policy.mkdir(parents=True)
        for name in ("changes.ts", "rules.ts"):
            (policy / name).write_text("// staged\n")
        (self.repo / "file").write_text("initial\n")
        self.git("add", ".", cwd=self.repo)
        self.git("commit", "-qm", "initial", cwd=self.repo)
        self.bin = self.base / "bin"
        self.bin.mkdir()
        fake = self.bin / "systemctl"
        fake.write_text("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$SYSTEMCTL_LOG\"\n"
                        "if [ \"${SYSTEMCTL_FAIL:-}\" = \"$2\" ]; then echo forced-failure >&2; exit 1; fi\n"
                        "case \"$2\" in is-enabled) echo enabled;; is-active) echo active;; esac\n")
        fake.chmod(0o755)
        self.log = self.base / "systemctl.log"
        self.env = {**os.environ, "PATH": f"{self.bin}:{os.environ['PATH']}",
                    "XDG_CONFIG_HOME": str(self.base / "config"),
                    "SYSTEMCTL_LOG": str(self.log), "GIT_CONFIG_GLOBAL": str(self.base / "none")}

    def git(self, *args, cwd=None):
        return subprocess.run(["git", *args], cwd=cwd or self.repo, text=True,
                              capture_output=True, check=True).stdout.strip()

    def command(self, action, cwd=None, fail=None):
        env = {**self.env}
        if fail:
            env["SYSTEMCTL_FAIL"] = fail
        return subprocess.run([sys.executable, str(SOURCE), action], cwd=cwd or self.repo,
                              env=env, text=True, capture_output=True)

    def paths(self, repo=None):
        repo = repo or self.repo
        gitdir = Path(self.git("rev-parse", "--absolute-git-dir", cwd=repo))
        units = list((self.base / "config/systemd/user").glob("*.service"))
        return gitdir / "landman-local-checks-hooks/pre-commit", units

    def test_install_repeat_status_remove_and_staged_hook(self):
        self.assertEqual(self.command("install").returncode, 0)
        hook, units = self.paths()
        self.assertEqual(len(units), 1)
        self.assertTrue(os.access(hook, os.X_OK))
        self.assertEqual(self.git("config", "--worktree", "--get", "core.hooksPath"), str(hook.parent))
        self.assertEqual(self.command("install").returncode, 0)
        status = self.command("status")
        self.assertIn("Pre-commit: installed", status.stdout)
        self.assertIn("is-active: active", status.stdout)
        unit = units[0].read_text()
        self.assertIn(" --watch\n", unit)
        self.assertIn("WorkingDirectory=" + str(self.repo).replace("%", "%%") + "\n", unit)
        self.assertIn("Environment=\"PATH=", unit)
        self.assertIn("%%", unit)  # systemd does not expand literal % in the worktree path
        # An unstaged selector must not change what the installed hook executes.
        (self.repo / "scripts/verification/paths.mjs").write_text("process.exit(0);\n")
        result = subprocess.run([str(hook)], cwd=self.repo, env=self.env, capture_output=True, text=True)
        self.assertEqual(result.returncode, 23, result.stderr)
        self.assertEqual(self.command("remove").returncode, 0)
        self.assertEqual(self.command("remove").returncode, 0)
        self.assertFalse(hook.exists())
        self.assertFalse(units[0].exists())
        self.assertEqual(self.git("config", "--local", "--get", "extensions.worktreeConfig"), "true")

    @unittest.skipUnless(shutil.which("systemd-analyze"), "systemd-analyze unavailable")
    def test_generated_unit_parses_with_special_path(self):
        self.assertEqual(self.command("install").returncode, 0)
        unit = self.paths()[1][0]
        result = subprocess.run(["systemd-analyze", "verify", str(unit)],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_incompatible_shared_config_blocks_install_before_changes(self):
        other = self.base / "linked"
        self.git("worktree", "add", "-q", "-b", "linked", str(other))
        for key, value in (("core.worktree", str(self.repo)), ("core.bare", "true")):
            with self.subTest(key=key):
                self.git("config", "--local", key, value)
                try:
                    result = self.command("install", cwd=other)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("shared Git", result.stderr)
                    self.assertFalse(self.log.exists())
                    self.assertNotIn("worktreeconfig", self.git("config", "--local", "--list", cwd=other))
                finally:
                    self.git("config", "--local", "--unset", key, cwd=other)

    def test_other_worktree_untouched(self):
        other = self.base / "other worktree"
        self.git("worktree", "add", "-q", "-b", "other", str(other))
        install = self.command("install")
        self.assertEqual(install.returncode, 0, install.stderr)
        other_gitdir = Path(self.git("rev-parse", "--absolute-git-dir", cwd=other))
        self.assertFalse((other_gitdir / "landman-local-checks-hooks").exists())
        self.assertNotEqual(self.git("config", "--worktree", "--get", "core.hooksPath"), "")
        check = subprocess.run(["git", "config", "--get", "core.hooksPath"], cwd=other,
                               env=self.env, capture_output=True)
        self.assertEqual(check.returncode, 1)

    def test_custom_hooks_path_and_unrelated_hook_remain(self):
        old = self.repo / "existing hooks"
        old.mkdir()
        (old / "pre-commit").write_text("#!/bin/sh\nexit 0\n")
        self.git("config", "--local", "core.hooksPath", str(old))
        result = self.command("install")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("already configured", result.stderr)
        self.assertEqual((old / "pre-commit").read_text(), "#!/bin/sh\nexit 0\n")
        self.assertFalse(self.paths()[1])

    def test_executable_default_hook_is_not_masked(self):
        hooks = self.repo / self.git("rev-parse", "--git-path", "hooks")
        existing = hooks / "pre-commit"
        existing.write_text("#!/bin/sh\nexit 0\n")
        existing.chmod(0o755)
        result = self.command("install")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("existing executable default Git hooks", result.stderr)
        self.assertEqual(existing.read_text(), "#!/bin/sh\nexit 0\n")
        self.assertFalse(self.paths()[1])

    def test_symlinked_hook_directories_are_refused(self):
        gitdir = Path(self.git("rev-parse", "--absolute-git-dir"))
        hooks = gitdir / "landman-local-checks-hooks"
        hooks.symlink_to(gitdir / "hooks", target_is_directory=True)
        result = self.command("install")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("symlinked hook directory", result.stderr)
        self.assertTrue(hooks.is_symlink())

    def test_failure_rolls_back_and_retry_works(self):
        result = self.command("install", fail="enable")
        self.assertNotEqual(result.returncode, 0)
        hook, units = self.paths()
        self.assertFalse(hook.exists())
        self.assertFalse(units)
        check = subprocess.run(["git", "config", "--get", "core.hooksPath"], cwd=self.repo,
                               env=self.env, capture_output=True)
        self.assertEqual(check.returncode, 1)
        self.assertEqual(self.command("install").returncode, 0)

    def test_unmanaged_unit_and_hook_changes_refused(self):
        self.assertEqual(self.command("install").returncode, 0)
        hook, units = self.paths()
        hook.write_text("#!/bin/sh\nexit 0\n")
        result = self.command("remove")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("changed", result.stderr)
        self.assertTrue(units[0].exists())


if __name__ == "__main__":
    unittest.main()
