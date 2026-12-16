import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "scripts/verification"))
import go_checks


class GoChecks(unittest.TestCase):
    def test_format_reports_syntax_errors_and_file_names(self):
        with tempfile.TemporaryDirectory() as cwd:
            subprocess.run(["git", "init", "-q"], cwd=cwd, check=True)
            source = Path(cwd) / "test file.go"
            for content, error in [
                ("package bad\nfunc {\n", "expected"),
                ("package ok\nfunc f(){}\n", "test file.go"),
            ]:
                source.write_text(content)
                result = subprocess.run(
                    [sys.executable, go_checks.__file__, "format"], cwd=cwd,
                    capture_output=True, text=True,
                )
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(error, result.stderr)

    def test_verification_does_not_read_operator_settings(self):
        with tempfile.TemporaryDirectory() as cwd:
            (Path(cwd) / ".env").write_text("$(error operator settings loaded)\n")
            command = ["make", "-n", "-f", str(ROOT / "Makefile")]
            subprocess.run(command + ["test", "check"], cwd=cwd, check=True, capture_output=True)
            mixed = subprocess.run(command + ["test", "api"], cwd=cwd, capture_output=True)
            self.assertNotEqual(mixed.returncode, 0)
            self.assertIn(b"separately", mixed.stderr)

    def test_isolated_race_runner_rejects_failed_and_skipped_tests(self):
        with tempfile.TemporaryDirectory() as cwd:
            root = Path(cwd)
            (root / "go.mod").write_text("module example.test/fixture\n\ngo 1.26\n")
            config = root / ".config/go"
            config.mkdir(parents=True)
            (config / "env").write_text("GOFLAGS=-skip=^TestResult$\n")
            source = root / "example_test.go"
            for action, diagnostic in [
                ('t.Skip("missing")', "Unexpected skip"),
                ('t.Fatal("failed fixture")', "failed fixture"),
            ]:
                source.write_text(f'''package fixture
import ("os"; "testing")
func TestSettings(t *testing.T) {{
    if os.Getenv("DATABASE_URL") != "" {{ t.Fatal("inherited database") }}
}}
func TestResult(t *testing.T) {{ {action} }}
''')
                result = subprocess.run(
                    [sys.executable, go_checks.__file__, "test"], cwd=cwd,
                    capture_output=True, text=True, env={**os.environ, "HOME": cwd, "DATABASE_URL": "forbidden",
                                            "GOCACHE": subprocess.check_output(["go", "env", "GOCACHE"], text=True).strip()},
                )
                self.assertNotEqual(result.returncode, 0)
                output = result.stdout + result.stderr
                self.assertNotIn("inherited database", output)
                self.assertIn(diagnostic, output)

    def test_skip_is_limited_to_an_exact_fixture(self):
        def events(package, test):
            return io.StringIO("\n".join(json.dumps(dict(Action=action, Package=package, Test=name))
                                        for action, name in [("pass", "TestA"), ("skip", test)]))

        go_checks.check_results(events("internal/connector/fema", "TestSavedUnionArchive"))
        for package, test in [("internal/jobs", "TestSavedUnionArchive"),
                              ("internal/connector/fema", "TestSavedUnionArchive/other")]:
            with self.assertRaisesRegex(SystemExit, "Unexpected skip"):
                go_checks.check_results(events(package, test))
        with self.assertRaisesRegex(SystemExit, "No Go tests"):
            go_checks.check_results([])
