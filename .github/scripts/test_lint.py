#!/usr/bin/env python3
"""Black-box regression tests of the lint gate using isolated Git repos and fake scanners."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
import unittest.mock
import shutil

SCRIPT = Path(__file__).resolve().parents[2] / "scripts/verification/lint.py"
MOCK = '''#!/usr/bin/env python3
import json, os, pathlib, sys
name = pathlib.Path(sys.argv[0]).name
root = pathlib.Path.cwd()
workflow = root / '.github/workflows/check.yml'
shell = root / 'check.sh'
go = root / 'main.go'
if name == 'actionlint':
    print('.github/workflows/check.yml:2:1: insecure workflow [rule]' if 'BAD' in workflow.read_text() else '')
    sys.exit(1 if 'BAD' in workflow.read_text() else 0)
if name == 'shellcheck':
    lines = shell.read_text().splitlines()
    print(json.dumps({'comments': [{'file':'check.sh','line':i,'column':1,'code':2086,'message':'Quote variable'} for i, line in enumerate(lines, 1) if line == 'BAD']}))
    sys.exit(1 if 'BAD' in shell.read_text() else 0)
if name == 'zizmor':
    findings = [{'ident':'danger', 'locations':[{'symbolic':{'key':{'Local':{'verbatim_path':'./.github/workflows/check.yml'}}, 'route':{'route':[{'Key':'jobs'}]}}}]}] if 'DANGER' in workflow.read_text() else []
    print(json.dumps(findings))
    sys.exit(1 if findings else 0)
if name in ('errcheck', 'gosec', 'govulncheck'):
    args = [arg for arg in sys.argv[1:] if not arg.startswith('-')]
    if (root / 'newpkg/added.go').exists():
        if sorted(args) != ['./.', './.hidden/cli', './newpkg']:
            sys.exit(7)
        if (root / 'ignored.go').exists() or (root / 'artifacts/nested/clone.go').exists():
            sys.exit(8)
        go = root / 'newpkg/added.go'
if name == 'errcheck':
    print(str(go.relative_to(root)) + ':2:1: unchecked error' if 'BAD' in go.read_text() else '')
    sys.exit(1 if 'BAD' in go.read_text() else 0)
if name == 'gosec':
    print(json.dumps({'Issues':[{'file':str(go), 'line':'2','rule_id':'G101','details':'hardcoded secret'}] if 'BAD' in go.read_text() else [], 'Golang errors':{}}))
    sys.exit(1 if 'BAD' in go.read_text() else 0)
if name == 'govulncheck':
    print(json.dumps({'config': {'scan_level':'symbol'}}))
    if 'BAD' in go.read_text():
        print(json.dumps({'finding': {'osv':'GO-2025-0001','trace':[{'module':'example.com/lib','package':'example.com/lib','function':'Unsafe'}]}}))
'''


class LintGateTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.repo = self.root / "repo"
        self.repo.mkdir()
        self.bin = self.root / "bin"
        self.bin.mkdir()
        for name in ("actionlint", "shellcheck", "zizmor", "errcheck", "gosec", "govulncheck"):
            path = self.bin / name
            path.write_text(MOCK)
            path.chmod(0o755)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.invalid")
        self.write("check.sh", "#!/bin/sh\necho ok\n")
        self.write(".github/workflows/check.yml", "name: check\non: push\n")
        self.write("main.go", "package main\nfunc main() {}\n")
        self.git("add", ".")
        self.git("commit", "-qm", "base")
        self.git("checkout", "-qb", "feature")

    def write(self, name, content):
        path = self.repo / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content)

    def git(self, *args):
        return subprocess.run(["git", *args], cwd=self.repo, check=True, capture_output=True, text=True).stdout.strip()

    def check(self, *flags, path=None):
        env = {**os.environ, "PATH": str(path or self.bin) + os.pathsep + os.environ["PATH"]}
        return subprocess.run([sys.executable, SCRIPT, "--base", "main", *flags], cwd=self.repo,
                              capture_output=True, text=True, env=env)

    def test_fast_compares_identity_not_totals_or_line_numbers(self):
        self.write("check.sh", "#!/bin/sh\nBAD\n")
        self.git("add", ".")
        self.git("commit", "-qm", "first finding")
        fail = self.check("--fast")
        self.assertEqual(fail.returncode, 1, fail.stderr)
        self.assertIn('NEW ["shellcheck"', fail.stdout)
        self.git("checkout", "main")
        self.write("check.sh", "#!/bin/sh\nBAD\n")
        self.git("add", ".")
        self.git("commit", "-qm", "old finding")
        self.git("checkout", "feature")
        self.git("rebase", "main")
        self.write("check.sh", "#!/bin/sh\n\nBAD\n")
        self.assertEqual(self.check("--fast").returncode, 0)
        self.write("check.sh", "#!/bin/sh\nBAD\nBAD\n")
        self.assertEqual(self.check("--fast").returncode, 1)
        self.write(".github/workflows/check.yml", "name: check\nBAD\n")
        self.assertEqual(self.check("--fast").returncode, 1)

    def test_replacing_a_finding_fails_with_unchanged_total(self):
        self.git("checkout", "main")
        self.write("check.sh", "#!/bin/sh\nBAD\n")
        self.git("add", ".")
        self.git("commit", "-qm", "existing shell finding")
        self.git("checkout", "feature")
        self.git("merge", "--ff-only", "main")
        self.write("check.sh", "#!/bin/sh\necho ok\n")
        self.write(".github/workflows/check.yml", "name: check\nBAD\n")
        result = self.check("--fast")
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn("1 new identities; 1 current, 1 base", result.stdout)

    def test_full_detects_go_findings_and_fast_skips_them(self):
        self.write("main.go", "package main\nBAD\n")
        self.assertEqual(self.check("--fast").returncode, 0)
        result = self.check()
        self.assertEqual(result.returncode, 1, result.stderr)
        for name in ("errcheck", "gosec", "govulncheck"):
            self.assertIn('NEW ["' + name + '"', result.stdout)

    def test_only_git_visible_go_sources_reach_all_three_scanners(self):
        self.write(".hidden/cli/tool.go", "package cli\n")
        self.write("testdata/fail/example.go", "fixture\n")
        self.write("vendor/library/source.go", "package library\n")
        self.git("add", ".")
        self.git("commit", "-qm", "tracked hidden package and fixtures")
        self.write(".gitignore", "artifacts/\nignored.go\n.hidden/\n")
        self.write("artifacts/nested/clone.go", "BAD\n")
        self.write("ignored.go", "BAD\n")
        self.write("newpkg/added.go", "package newpkg\n")
        result = self.check()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.write("newpkg/added.go", "package newpkg\nBAD\n")
        result = self.check()
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        for name in ("errcheck", "gosec", "govulncheck"):
            self.assertIn('NEW ["' + name + '"', result.stdout)
        self.assertIn("newpkg/added.go", result.stdout)

    def test_empty_go_selection_is_an_error(self):
        (self.repo / "main.go").unlink()
        result = self.check()
        self.assertEqual(result.returncode, 2)
        self.assertIn("no Go packages found", result.stderr)

    def test_protects_policy_and_suppressions_even_if_findings_drop(self):
        self.write("check.sh", "#!/bin/sh\n# shellcheck disable=SC2086\necho ok\n")
        result = self.check("--fast")
        self.assertEqual(result.returncode, 2)
        self.assertIn("new suppression", result.stderr)
        self.write("check.sh", "#!/bin/sh\necho ok\n")
        self.write(".shellcheckrc", "disable=all\n")
        self.git("add", ".")
        self.assertIn("protected lint policy", self.check("--fast").stderr)
        (self.repo / ".shellcheckrc").unlink()
        self.git("reset", "-q", "--", ".shellcheckrc")
        self.write("scripts/verification/lint.py", "print('disabled')\n")
        self.git("add", ".")
        self.git("commit", "-qm", "introduce policy")
        self.git("checkout", "main")
        self.git("merge", "--ff-only", "feature")
        self.git("checkout", "feature")
        self.write("scripts/verification/lint.py", "print('skipped')\n")
        self.assertIn("protected lint policy", self.check("--fast").stderr)

    def test_new_bypasses_are_rejected_before_scanning(self):
        for line in ["continue-on-error: true", "run: test-app || true", "run: lint --exit-zero"]:
            self.write(".github/workflows/check.yml", line + "\n")
            self.assertIn("new suppression", self.check("--fast").stderr, line)
        self.write(".github/workflows/check.yml", "continue-on-error: false\n")
        self.assertEqual(self.check("--fast").returncode, 0)
        self.write("ui/tests/new.spec.ts", "test.skip('hidden failure')\n")
        self.assertIn("new suppression", self.check("--fast").stderr)

    def test_scanner_errors_fail_closed(self):
        (self.bin / "shellcheck").unlink()
        for tool in ("git", "python3"):
            (self.bin / tool).symlink_to(shutil.which(tool))
        with unittest.mock.patch.dict(os.environ, {"PATH": str(self.bin)}):
            self.assertIn("missing shellcheck", self.check("--fast").stderr)
        (self.bin / "shellcheck").write_text("#!/bin/sh\necho unexpected-output\nexit 1\n")
        (self.bin / "shellcheck").chmod(0o755)
        result = self.check("--fast")
        self.assertEqual(result.returncode, 2)
        self.assertIn("ERROR", result.stderr)

    def test_gosec_load_errors_fail_closed(self):
        gosec = self.bin / "gosec"
        gosec.write_text('#!/bin/sh\nprintf \'{"Golang errors":{"main.go":["typecheck failed"]},"Issues":[]}\\n\'\nexit 1\n')
        gosec.chmod(0o755)
        result = self.check()
        self.assertEqual(result.returncode, 2)
        self.assertIn("gosec scan errors", result.stderr)

    def test_requires_explicit_valid_base(self):
        self.assertEqual(self.check("--fast").returncode, 0)
        self.assertEqual(self.check("--fast", "--base", "does-not-exist").returncode, 2)
        self.assertEqual(self.check("--fast", "--base", "--dangerous").returncode, 2)


if __name__ == "__main__":
    unittest.main()
