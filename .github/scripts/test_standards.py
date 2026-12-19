"""Test the Go standards gate with disposable Git revisions and scanner processes."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[2] / "scripts/verification/standards.py"

SCANNER = """#!/usr/bin/env python3
import json, pathlib, sys
rules = ['bodyclose', 'contextcheck', 'err113', 'errcheck', 'errorlint', 'noctx',
         'rowserrcheck', 'sloglint', 'sqlclosecheck', 'wrapcheck']
if pathlib.Path('errors.go').exists():
    lines = rules
else:
    assert './internal' in sys.argv and './...' not in sys.argv
    assert not any('node_modules' in arg for arg in sys.argv)
    assert not pathlib.Path('internal/ignored.go').exists()
    lines = pathlib.Path('internal/example.go').read_text().splitlines()
if 'crash' in lines:
    sys.exit(7)
if 'disabled' in lines:
    rules.remove('errcheck')
if 'broken' in lines:
    print('{}')
    sys.exit(0)
issues = [{'FromLinter': line.split()[0], 'Text': 'fixture issue',
           'Pos': {'Filename': 'internal/example.go', 'Line': i}}
          for i, line in enumerate(lines, 1) if line and line != 'disabled']
if pathlib.Path('errors.go').exists():
    issues.extend({'FromLinter': 'rowserrcheck', 'Text': 'rows.Err must be checked',
                   'Pos': {'Filename': name, 'Line': 1}} for name in ('errors.go', 'pgx.go'))
print(json.dumps({'Issues': issues, 'Report': {'Linters': [
    {'Name': rule, 'Enabled': True} for rule in rules]}}))
"""

BUILD = """#!/usr/bin/env python3
from pathlib import Path
import sys
assert sys.argv[1:3] == ['build', '-o']
target = Path(sys.argv[3])
target.write_text('#!/bin/sh\\ntest "$1" = internal/example.go || exit 9\\necho "[]"\\n')
target.chmod(0o755)
"""


class StandardsTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.file = self.root / "internal/example.go"
        self.file.parent.mkdir()
        self.file.write_text("errcheck first\n")
        for args in (["init", "-q"], ["add", "."], ["-c", "user.email=test@example.invalid",
                     "-c", "user.name=Fixture", "commit", "-qm", "parent"]):
            subprocess.run(["git", *args], cwd=self.root, check=True)
        for name, body in (("golangci-lint", SCANNER), ("go", BUILD)):
            tool = self.root / name
            tool.write_text(body)
            tool.chmod(0o755)

    def check(self, source, code, *flags):
        self.file.write_text(source)
        result = subprocess.run(
            [sys.executable, SCRIPT, "--base", "HEAD", *flags], cwd=self.root,
            env=dict(os.environ, PATH=str(self.root) + os.pathsep + os.environ["PATH"]),
            capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, code, result.stdout + result.stderr)
        return result.stdout + result.stderr

    def test_unchanged_shifted_and_removed_findings_pass(self):
        self.assertIn("1 unchanged", self.check("\nerrcheck first\n", 0))
        self.assertIn("1 removed", self.check("", 0))

    def test_installed_packages_are_not_project_files(self):
        (self.root / ".gitignore").write_text("ui/node_modules/\ninternal/ignored.go\n")
        (self.root / "internal/ignored.go").write_text("not valid Go")
        package = self.root / "ui/node_modules/example"
        package.mkdir(parents=True)
        (package / "third_party.go").write_text("package external")
        self.check("errcheck first", 0)

    def test_replacement_and_duplicate_fail(self):
        self.assertIn("internal/example.go:1: error [errcheck]", self.check("errcheck other\n", 1))
        self.assertIn("internal/example.go:2: error [errcheck]", self.check("errcheck first\n" * 2, 1))

    def test_watch_reuses_only_the_same_base_and_always_checks_edits(self):
        cache = self.root / "watch.json"
        flags = ("--watch-cache", cache)
        self.check("errcheck first", 0, *flags)
        self.assertNotIn("errcheck first", cache.read_text())
        self.check("errcheck second", 1, *flags)
        subprocess.run(["git", "-c", "user.email=test@example.invalid", "-c", "user.name=Fixture",
                        "commit", "-qam", "parent changed"], cwd=self.root, check=True)
        self.check("errcheck second", 0, *flags)

    def test_style_suggestions_do_not_mask_errors(self):
        advice = "wrapcheck\nerr113\n"
        self.assertIn("2 new suggestions", self.check(advice, 0))
        self.assertIn("1 new errors", self.check(advice + "bodyclose\n", 1))

    def test_tool_failure_is_not_a_clean_comparison(self):
        for source in ("crash", "disabled", "broken", "typecheck"):
            with self.subTest(source=source):
                self.assertIn("scan failed", self.check(source, 2))
