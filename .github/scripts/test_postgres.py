"""Guard the PostGIS runner's matrix, skip gate, and disposable Docker lifecycle."""

import importlib.util
import os
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch

SCRIPT = Path(__file__).resolve().parents[2] / "scripts/verification/postgres.py"
spec = importlib.util.spec_from_file_location("postgres_verification", SCRIPT)
postgres = importlib.util.module_from_spec(spec)
spec.loader.exec_module(postgres)


class PostgresRunnerTests(unittest.TestCase):
    def test_setup_and_reset_ignore_operator_settings(self):
        poison = {"PGHOSTADDR": "192.0.2.1", "PGSERVICE": "invalid", "GOOSE_TABLE": "wrong"}
        with patch.dict(os.environ, poison), patch.object(postgres.subprocess, "run") as run:
            postgres.migrate(54881, "landman_api_test_fema", "goose")
            postgres.reset_fema(54881, "goose")
        self.assertEqual(len(run.call_args_list), 5)
        for call in run.call_args_list:
            self.assertEqual(call.kwargs["env"], {"PATH": os.environ["PATH"]})
            args = call.args[0]
            if args[0] == "goose":
                self.assertIn("-env=none", args)
            else:
                self.assertEqual(args[:2], ("psql", "-X"))

    def test_matrix_matches_tagged_packages(self):
        postgres.check()

    def test_new_tagged_package_fails_check(self):
        with patch.object(postgres, "tagged_packages", return_value=set(postgres.MATRIX) | {"./internal/new"}):
            with self.assertRaisesRegex(RuntimeError, "./internal/new"):
                postgres.check()

    def test_unexpected_skip_fails_even_when_go_test_passes(self):
        events = ['{"Action":"skip","Test":"TestNewSkip"}\n', '{"Action":"pass","Package":"example"}\n']
        class Process:
            stdout = events
            def wait(self):
                return 0
        with patch.object(postgres.subprocess, "Popen", return_value=Process()):
            with self.assertRaisesRegex(RuntimeError, "TestNewSkip"):
                postgres.test_package("./internal/jobs", 54881, {}, "/tmp/worker")

    def test_missing_target_fails_even_with_a_passing_package(self):
        class Process:
            stdout = ['{"Action":"pass","Test":"TestOther"}\n', '{"Action":"pass","Package":"example"}\n']

            def wait(self):
                return 0

        with patch.object(postgres.subprocess, "Popen", return_value=Process()):
            with self.assertRaisesRegex(RuntimeError, "TestFloodMapAndParcelEvidence"):
                postgres.test_package("./internal/parcelapi", 54881, {"FEMA_PORT": "54882"},
                                      "worker", run="^TestFloodMapAndParcelEvidence$")
            with self.assertRaisesRegex(RuntimeError, "blocked-finalization/sigterm"):
                postgres.test_package("./cmd/property-records", 54881, {}, "worker")

    def test_failed_go_test_fails_even_without_failed_event(self):
        class Process:
            stdout = ['{"Action":"pass","Package":"example"}\n']
            def wait(self):
                return 1
        with patch.object(postgres.subprocess, "Popen", return_value=Process()):
            with self.assertRaisesRegex(RuntimeError, "exit=1"):
                postgres.test_package("./internal/jobs", 54881, {}, "/tmp/worker")

    def test_fresh_parcel_replay_pass_and_missing_target(self):
        class Process:
            stdout = ['{"Action":"pass","Test":"TestFreshBaselineCaptureReplayFence"}\n',
                      '{"Action":"pass","Package":"example"}\n']

            def wait(self):
                return 0

        package = "./internal/connector/union/parceljob"
        target = "^TestFreshBaselineCaptureReplayFence$"
        with patch.object(postgres.subprocess, "Popen", return_value=Process()) as run:
            postgres.test_package(package, 54881, {}, "", run=target)
            args = run.call_args.args[0]
            self.assertEqual(args[:3], ["bash", "scripts/verification/collector-network.sh", "54881"])
            self.assertEqual(args[-2:], ["-run", target])
        Process.stdout = ['{"Action":"pass","Test":"TestOther"}\n', '{"Action":"pass","Package":"example"}\n']
        with patch.object(postgres.subprocess, "Popen", return_value=Process()):
            with self.assertRaisesRegex(RuntimeError, "missing required passes=.*TestFreshBaselineCaptureReplayFence"):
                postgres.test_package(package, 54881, {}, "", run=target)

    def test_collectors_use_loopback_only_network(self):
        class Process:
            stdout = ['{"Action":"pass","Test":"TestFixture"}\n', '{"Action":"pass","Package":"example"}\n']

            def wait(self):
                return 0

        for package in ("./cmd/landman", "./internal/soil", "./internal/vacancy"):
            with self.subTest(package=package), patch.object(postgres.subprocess, "Popen", return_value=Process()) as run:
                postgres.test_package(package, 54881, {}, "")
                self.assertEqual(run.call_args.args[0][:3], ["bash", "scripts/verification/collector-network.sh", "54881"])

    def test_disposable_container_cleanup_when_port_unsafe(self):
        calls = []
        def fake(*args, **kwargs):
            calls.append(args)
            if args[:2] == ("docker", "port"):
                return subprocess.CompletedProcess(args, 0, "127.0.0.1:5432\n")
            return subprocess.CompletedProcess(args, 0, "ok\n")
        with patch.object(postgres, "command", side_effect=fake):
            with self.assertRaisesRegex(RuntimeError, "unsafe Docker port"):
                with postgres.disposable_postgis():
                    pass
        self.assertEqual(calls[0][:5], ("docker", "run", "-d", "--name", calls[0][4]))
        self.assertTrue(calls[0][4].startswith("landman-postgres-verification-"))
        self.assertIn("127.0.0.1::5432", calls[0])
        self.assertEqual(calls[-1][:3], ("docker", "rm", "-f"))
        self.assertEqual(calls[-1][3], calls[0][4])


if __name__ == "__main__":
    unittest.main()
