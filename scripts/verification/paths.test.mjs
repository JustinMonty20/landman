import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { createInterface } from 'node:readline';
import { copyFileSync, existsSync, globSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { applicable, parseRules, plan } from '../../.pi/extensions/path-verification/rules.ts';

const rules = parseRules(JSON.parse(readFileSync('.pi/verification-rules.json', 'utf8')));
test('the branch report includes commits, renames, untracked files and working changes', t => {
  const cwd = mkdtempSync(join(tmpdir(), 'checks-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd });
  const report = () => execFileSync(process.execPath, [resolve('scripts/verification/paths.mjs')], {
    cwd, env: { ...process.env, CHECK_BASE: 'base' }, encoding: 'utf8', stdio: 'pipe',
  });
  git('init', '-q');
  git('config', 'user.email', 'test@example.invalid');
  git('config', 'user.name', 'Fixture');
  mkdirSync(join(cwd, '.pi'));
  copyFileSync('.pi/verification-rules.json', join(cwd, '.pi/verification-rules.json'));
  mkdirSync(join(cwd, 'ui'));
  writeFileSync(join(cwd, 'ui/file'), '');
  git('add', '.');
  git('commit', '-qm', 'base');
  git('tag', 'base');
  assert.equal(report(), '');
  git('mv', 'ui/file', 'README.md');
  git('commit', '-qm', 'rename');
  assert.match(report(), /required make check-browser/);
  writeFileSync(join(cwd, 'go.mod'), '');
  assert.match(report(), /required make check-go/);
  git('add', 'go.mod');
  assert.match(report(), /required make check-db/);
  writeFileSync(join(cwd, '.pi/verification-rules.json'), '{');
  assert.throws(report);
});

test('a child uses its configured parent even after the branches diverge', t => {
  const cwd = mkdtempSync(join(tmpdir(), 'stack-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
  const base = (CHECK_BASE = '') => execFileSync(process.execPath,
    [resolve('scripts/verification/paths.mjs'), '--base'], {
      cwd, env: { ...process.env, CHECK_BASE }, encoding: 'utf8', stdio: 'pipe',
    }).trim();
  git('init', '-q', '-b', 'parent');
  git('config', 'user.email', 'test@example.invalid');
  git('config', 'user.name', 'Fixture');
  git('commit', '--allow-empty', '-qm', 'main');
  git('branch', 'origin/main');
  git('commit', '--allow-empty', '-qm', 'parent');
  const common = git('rev-parse', 'HEAD');
  git('branch', 'child');
  git('commit', '--allow-empty', '-qm', 'new parent');
  git('switch', '-q', 'child');
  git('commit', '--allow-empty', '-qm', 'child work');
  git('config', 'branch.child.gh-merge-base', 'parent');
  assert.equal(base(), common);
  assert.equal(base('parent'), common);
  assert.equal(base('origin/main'), git('rev-parse', 'origin/main'));
  assert.throws(() => base('missing'));
});

test('pre-commit checks only the staged tree, including a partial commit index', t => {
  const cwd = mkdtempSync(join(tmpdir(), 'staged checks-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const git = (...args) => execFileSync('git', args, { cwd, encoding: 'utf8', stdio: 'pipe' }).trim();
  git('init', '-q');
  git('config', 'user.email', 'test@example.invalid');
  git('config', 'user.name', 'Fixture');
  mkdirSync(join(cwd, '.pi'));
  copyFileSync('.pi/verification-rules.json', join(cwd, '.pi/verification-rules.json'));
  writeFileSync(join(cwd, 'Makefile'), [
    'check-standards:', '\t@grep -qx good example.go && test ! -e private && test "$$(git rev-parse HEAD)" = "$$CHECK_BASE"',
    'check-lint-fast:', '\t@true', '',
  ].join('\n'));
  const file = join(cwd, 'example.go');
  writeFileSync(file, 'initial');
  git('add', '.');
  git('commit', '-qm', 'base');
  const staged = (env = process.env) => execFileSync(process.execPath,
    [resolve('scripts/verification/paths.mjs'), '--staged'], { cwd, env, encoding: 'utf8', stdio: 'pipe' });
  writeFileSync(join(cwd, 'private'), 'not staged');
  writeFileSync(file, 'bad');
  git('add', 'example.go');
  writeFileSync(file, 'good');
  assert.throws(() => staged());
  assert.throws(() => staged({ ...process.env, GNUMAKEFLAGS: '-n' }));
  assert.equal(git('show', ':example.go'), 'bad');
  assert.equal(readFileSync(file, 'utf8'), 'good');
  const env = { ...process.env, GIT_INDEX_FILE: join(cwd, '.git', 'partial') };
  execFileSync('git', ['read-tree', 'HEAD'], { cwd, env });
  execFileSync('git', ['add', 'example.go'], { cwd, env });
  writeFileSync(file, 'bad');
  assert.match(staged(env), /Staged checks:.*check-standards/);
  assert.equal(git('show', ':example.go'), 'bad');
  assert.throws(() => staged());

  const hook = join(cwd, '.git', 'hooks', 'pre-commit');
  mkdirSync(join(cwd, '.git', 'hooks'), { recursive: true });
  git('config', 'core.hooksPath', join(cwd, '.git', 'hooks'));
  git('config', 'commit.gpgSign', 'false');
  symlinkSync(resolve('scripts/verification/paths.mjs'), join(cwd, '.git', 'paths.mjs'));
  writeFileSync(hook, '#!/bin/sh\nexec node .git/paths.mjs --staged\n', { mode: 0o755 });
  assert.throws(() => git('commit', '-qm', 'bad'));
  writeFileSync(file, 'good');
  git('commit', '-qm', 'partial', '--only', '--', 'example.go');
  assert.equal(git('show', 'HEAD:example.go'), 'good');
});

test('watch runs fast checks and detects deletion after failure', { timeout: 15000 }, async t => {
  const cwd = mkdtempSync(join(tmpdir(), 'watch-'));
  execFileSync('git', ['init', '-q'], { cwd });
  mkdirSync(join(cwd, '.pi'));
  copyFileSync('.pi/verification-rules.json', join(cwd, '.pi/verification-rules.json'));
  const page = join(cwd, 'ui/example.ts');
  mkdirSync(join(cwd, 'ui'));
  writeFileSync(page, 'invalid');
  writeFileSync(join(cwd, 'Makefile'), [
    'check-ui-fast:', '\t@test ! -e ui/example.ts',
    'check-standards-watch:', '\t@test -n "$$STANDARDS_WATCH_CACHE" && test ! -e example.go',
    'check-source check-paths check-migrations check-lint-fast:', '\t@true', '',
  ].join('\n'));
  const child = spawn(process.execPath, [resolve('scripts/verification/paths.mjs'), '--watch'], { cwd });
  const lines = createInterface({ input: child.stdout });
  t.after(() => {
    child.kill();
    rmSync(cwd, { recursive: true, force: true });
  });
  t.signal.addEventListener('abort', () => child.kill());
  const result = async () => {
    let line;
    do {
      [line] = await once(lines, 'line', { signal: t.signal });
    } while (!line.startsWith('Fast checks'));
    return line;
  };
  assert.equal(await result(), 'Fast checks failed.');
  rmSync(page);
  assert.equal(await result(), 'Fast checks passed.');
  writeFileSync(join(cwd, 'example.go'), 'invalid');
  assert.equal(await result(), 'Fast checks failed.');
  rmSync(join(cwd, 'example.go'));
  assert.equal(await result(), 'Fast checks passed.');
});

test('each browser page has an assigned Playwright spec', () => {
  const pages = {
    '+page.svelte': 'discovery',
    'coverage/+page.svelte': 'coverage',
    'leads/+page.svelte': 'favorites',
    'leads/owner/+page.svelte': 'owner-contacts',
    'notes/+page.svelte': 'parcel-notes',
    'tasks/+page.svelte': 'tasks-workflow',
  };
  assert.deepEqual(globSync('**/+page.svelte', { cwd: 'ui/src/routes' }).sort(),
    Object.keys(pages).sort(), 'Assign each page a browser test in paths.test.mjs');
  for (const spec of Object.values(pages)) {
    assert.ok(existsSync('ui/tests/' + spec + '.spec.ts'), 'Missing browser spec for ' + spec);
  }
});

test('each executable has a test package and a verification rule', () => {
  for (const main of globSync('cmd/*/main.go')) {
    const folder = main.slice(0, -'main.go'.length);
    assert.ok(globSync(folder + '*_test.go').length, 'Add tests for ' + main);
    assert.ok(applicable(rules, [main]).some(r => r.required && r.id === 'go'), main);
  }
});

test('product verification skills use the shared directory only', () => {
 for (const name of ['verify-landman', 'verify-landman-cli', 'verify-landman-api', 'verify-landman-tax', 'verify-landman-ui']) {
  assert.ok(existsSync('.agents/skills/' + name + '/SKILL.md'), name);
 }
 assert.deepEqual(globSync('**/*', { cwd: '.cursor/skills' }), []);
});

const go = ['make check-go', 'make check-db', 'make check-lint', 'make check-standards'];
const scripts = ['make check-scripts', 'make check-lint'];
const ui = ['make check-ui', 'make check-browser'];

for (const [paths, expected] of [
  [['cmd/new/main.go', 'internal/jobs/runner_test.go'], [...go, 'make check-paths']],
  [['go.mod'], go],
 [['.agents/skills/verify-landman-cli/cmd/verify-landman/main.go'], ['make check-go', 'make check-lint', 'make check-standards']],
 [['.agents/skills/verify-landman-ui/SKILL.md'], ui],
  [['scripts/verification/standards.yml'], [...scripts, 'make check-standards']],
  [['scripts/verification/landmancheck/main.go'], [...scripts, 'make check-go', 'make check-standards']],
  [['internal/jobs/postgres.go'], go],
  [['Makefile'], [...go, ...ui, 'make check-paths', 'make check-scripts']],
  [['ui/tests/fixtures.ts'], [...ui, 'make check-lint', 'make check-paths']],
  [['internal/jobs/testdata/queue.json'], go.slice(0, 2)],
  [['db/migrations/000001_create.sql'], ['make check-db', 'make check-scripts']],
  [['ui/tests/new.spec.ts', 'ui/src/routes/+page.svelte'], [...ui, 'make check-lint', 'make check-paths']],
  [['ui/package-lock.json', 'cmd/api/main.go'], [...go, ...ui, 'make check-paths']],
  [['.github/workflows/new.yml'], scripts],
  [['.pi/verification-rules.json'], ['make check-scripts', 'make check-paths']],
  [['scripts/verification/postgres.py'], ['make check-db', ...scripts]],
  [['scripts/verification/collector-network.sh'], ['make check-db', ...scripts]],
  [['infra/terraform/main.tf'], ['verify-tfe']],
  [['docs/example.md'], []],
]) {
  test('required checks for ' + paths.join(', '), () => {
    const checks = plan(applicable(rules, paths));
    assert.ok(checks.every(row => row.required));
    assert.deepEqual(checks.map(({ check }) => check.command ?? check.name).sort(), expected.toSorted());
  });
}
