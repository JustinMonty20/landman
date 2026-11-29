"""Exercise the CI browser setup with disposable Chrome launchers, not a live browser."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


SCRIPT = Path(__file__).with_name("setup-records-browser.sh")
FAKE_CHROME = """#!/bin/sh
if [ "$1" = '--version' ]; then
  echo 'Google Chrome 123.0'
  exit 0
fi
printf '%s\\n' "$@" > "$FAKE_ARGS"
for arg in "$@"; do
  case "$arg" in --user-data-dir=*) printf '%s\\n' "${arg#*=}" > "$FAKE_PROFILE";; esac
done
case "$FAKE_BEHAVIOR" in
  fail) echo 'FATAL: No usable sandbox' >&2; exit 1;;
  hang) sleep 30;;
  empty) exit 0;;
esac
echo '<html><head></head><body></body></html>'
"""


class SetupRecordsBrowserTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        for tool in ("mktemp", "rm", "grep", "timeout", "sleep"):
            (self.bin / tool).symlink_to(shutil.which(tool))
        self.runner_temp = self.root / "runner"
        self.runner_temp.mkdir()
        self.github_env = self.root / "github-env"
        self.github_env.write_text("ORIGINAL=unchanged\n")
        self.args = self.root / "args"
        self.profile = self.root / "profile"
        self.env = {
            **os.environ,
            "PATH": str(self.bin),
            "RUNNER_TEMP": str(self.runner_temp),
            "GITHUB_ENV": str(self.github_env),
            "FAKE_BEHAVIOR": "success",
            "FAKE_ARGS": str(self.args),
            "FAKE_PROFILE": str(self.profile),
        }

    def chrome(self, name="google-chrome", executable=True):
        chrome = self.bin / name
        chrome.write_text(FAKE_CHROME)
        chrome.chmod(0o755 if executable else 0o644)
        return chrome

    def run_setup(self):
        return subprocess.run([shutil.which("bash"), str(SCRIPT)], env=self.env,
                              capture_output=True, text=True, timeout=35)

    def assert_no_export_or_profile(self):
        self.assertEqual(self.github_env.read_text(), "ORIGINAL=unchanged\n")
        self.assertEqual(list(self.runner_temp.iterdir()), [])

    def test_selects_executable_packaged_chrome_and_exports_only_after_navigation(self):
        self.chrome(executable=False)
        browser = self.chrome("google-chrome-stable")
        result = self.run_setup()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Google Chrome 123.0", result.stdout)
        self.assertEqual(self.github_env.read_text(), f"ORIGINAL=unchanged\nTEST_CHROMIUM={browser}\n")
        self.assertIn("--dump-dom\nabout:blank\n", self.args.read_text())
        self.assertNotIn("--no-sandbox", self.args.read_text())
        self.assertFalse(Path(self.profile.read_text().strip()).exists())
        self.assertEqual(list(self.runner_temp.iterdir()), [])

    def test_missing_browser_fails_without_export(self):
        result = self.run_setup()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("No executable packaged Google Chrome", result.stderr)
        self.assert_no_export_or_profile()

    def test_sandbox_failure_cleans_private_profile_without_export(self):
        self.chrome()
        self.env["FAKE_BEHAVIOR"] = "fail"
        result = self.run_setup()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("No usable sandbox", result.stderr)
        self.assertFalse(Path(self.profile.read_text().strip()).exists())
        self.assert_no_export_or_profile()

    def test_successful_exit_without_rendered_document_is_not_success(self):
        self.chrome()
        self.env["FAKE_BEHAVIOR"] = "empty"
        result = self.run_setup()
        self.assertNotEqual(result.returncode, 0)
        self.assert_no_export_or_profile()

    def test_hung_navigation_has_bounded_runtime_and_cleans_profile(self):
        self.chrome()
        self.env["FAKE_BEHAVIOR"] = "hang"
        result = self.run_setup()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("could not start", result.stderr)
        self.assertFalse(Path(self.profile.read_text().strip()).exists())
        self.assert_no_export_or_profile()

    def test_missing_runner_inputs_fail_before_browser_start(self):
        self.chrome()
        del self.env["GITHUB_ENV"]
        result = self.run_setup()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("GITHUB_ENV", result.stderr)
        self.assertFalse(self.args.exists())
        self.assert_no_export_or_profile()


if __name__ == "__main__":
    unittest.main()
