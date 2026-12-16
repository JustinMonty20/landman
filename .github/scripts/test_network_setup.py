"""Exercise hosted-runner setup without changing host permissions."""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("setup-test-network.sh")


class NetworkSetupTests(unittest.TestCase):
    def test_failed_probe_stops_before_tests(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            for name, body in {
                "sudo": "touch called",
                "unshare": "exit 1",
                "stat": "echo 0",
            }.items():
                path = root / name
                path.write_text("#!/bin/sh\n" + body + "\n")
                path.chmod(0o555)
            env = {"PATH": directory + os.pathsep + os.environ["PATH"], "GITHUB_ACTIONS": "true"}
            for runner in ("self-hosted", "github-hosted"):
                result = subprocess.run(["bash", SCRIPT], cwd=root, env=dict(env, RUNNER_ENVIRONMENT=runner))
                self.assertNotEqual(result.returncode, 0)
                self.assertEqual((root / "called").exists(), runner == "github-hosted" and os.getuid() != 0)
