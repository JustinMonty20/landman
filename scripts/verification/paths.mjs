import { execFileSync, spawnSync } from 'node:child_process';
import { lstatSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout } from 'node:timers/promises';
import { comparisonBase } from '../../.pi/extensions/path-verification/changes.ts';
import { applicable, parseRules, plan } from '../../.pi/extensions/path-verification/rules.ts';

const git = (...args) => execFileSync('git', args, { encoding: 'utf8' }).split('\0').filter(Boolean);

const policy = '.pi/verification-rules.json';

function selected(paths, source = readFileSync(policy, 'utf8')) {
  const rules = parseRules(JSON.parse(source));
  return plan(applicable(rules, paths));
}

function list() {
  const ancestor = comparisonBase('.');
  const paths = [
    ...git('diff', '--name-only', '--no-renames', '-z', ancestor, 'HEAD', '--'),
    ...git('diff', '--name-only', '--no-renames', '-z', '--'),
    ...git('diff', '--name-only', '--no-renames', '--cached', '-z', '--'),
    ...git('ls-files', '--others', '--exclude-standard', '-z'),
  ];
  for (const { check, required } of selected(paths)) {
    const label = check.type === 'skill' ? 'skill: ' + check.name : check.command;
    console.log(required ? 'required' : 'advisory', label);
  }
}

// These targets cannot approve rules or issue Pi receipts.
const fast = new Map([
  ['make check-go', 'check-source'],
  ['make check-standards', 'check-standards-watch'],
  ['make check-ui', 'check-ui-fast'],
  ['make check-scripts', 'check-migrations'],
  ['make check-paths', 'check-paths'],
  ['make check-lint', 'check-lint-fast'],
]);

function targetsFor(checks) {
  return [...new Set(checks.map(({ check }) => fast.get(check.command)).filter(Boolean))];
}

function staged() {
  const head = git('rev-parse', '--verify', 'HEAD')[0].trim();
  const tree = git('write-tree')[0].trim();
  if (process.argv[3] && process.argv[3] !== tree) throw new Error('Index changed while loading checks.');
  const paths = git('diff', '--name-only', '--no-renames', '-z', head, tree, '--');
  if (!paths.length) return;
  const checks = [head, tree].flatMap(ref => selected(paths, git('show', ref + ':' + policy)[0]));
  const targets = targetsFor(checks).map(t => t === 'check-standards-watch' ? 'check-standards' : t);
  if (!targets.length) return;

  // A commit can use an alternate index. Materialize that tree, never the working copy.
  const cwd = mkdtempSync(join(tmpdir(), 'landman-staged-'));
  try {
    const env = { ...process.env, CHECK_BASE: head };
    for (const key of git('rev-parse', '--local-env-vars')[0].trim().split('\n')) delete env[key];
    for (const key of ['MAKEFLAGS', 'GNUMAKEFLAGS', 'MFLAGS', 'MAKEFILES', 'MAKE', 'MAKEOVERRIDES']) {
      delete env[key];
    }
    const snapshotGit = (...args) => execFileSync('git', ['-c', 'core.hooksPath=/dev/null', ...args], { cwd, env });
    snapshotGit('init', '-q', '--template=');
    // Keep object access local to this snapshot. Tests create unrelated repositories.
    writeFileSync(join(cwd, '.git/objects/info/alternates'),
      git('rev-parse', '--path-format=absolute', '--git-path', 'objects')[0]);
    snapshotGit('update-ref', 'HEAD', head);
    snapshotGit('read-tree', '--reset', '-u', tree);
    if (targets.includes('check-ui-fast') && lstatSync(join(cwd, 'ui')).isDirectory()) {
      symlinkSync(join(process.cwd(), 'ui/node_modules'), join(cwd, 'ui/node_modules'), 'dir');
    }
    console.log('Staged checks:', targets.join(' '));
    const result = spawnSync('make', ['-f', 'Makefile', '-k', ...targets], { cwd, env, stdio: 'inherit' });
    if (result.error) throw result.error;
    process.exitCode = result.status ?? 1;
    if (git('write-tree')[0].trim() !== tree) throw new Error('Index changed during checks. Retry the commit.');
  } finally {
    rmSync(cwd, { recursive: true, force: true });
  }
}

function locationsOf(result) {
  const locations = new Set();
  for (const line of (result.stdout + '\n' + result.stderr).split('\n')) {
    // Do not copy arbitrary command output or source lines into Pi.
    const match = line.match(/^(?:\.\/)?([a-zA-Z0-9_./-]+:\d+(?::\d+)?)(?:[: ]|$)/);
    if (match && match[1].length < 160 && locations.size < 8) locations.add(match[1]);
  }
  return [...locations];
}

export async function watch(authorized) {
  const { snapshot, stamp, reportPath, writePrivate } = await import('./project.mjs');
  const root = process.cwd();
  const report = authorized && reportPath(root);
  const dir = mkdtempSync(join(tmpdir(), 'landman-watch-'));
  const cache = join(dir, 'base.json');
  process.once('exit', () => rmSync(dir, { recursive: true, force: true }));
  process.once('SIGTERM', () => process.exit(143));
  process.once('SIGINT', () => process.exit(130));
  const failures = new Map();
  let before = new Map();
  for (;;) {
    const after = snapshot(root);
    const paths = new Set([...before.keys(), ...after.keys()]);
    const changed = [...paths].filter(p => before.get(p) !== after.get(p));
    if (changed.length && authorized && !authorized()) return;
    if (changed.length) {
      const version = report && stamp(root, after);
      const outcomes = new Map();
      if (changed.some(p => p.startsWith('scripts/verification/') || p === 'Makefile')) {
        rmSync(cache, { force: true });
      }
      const targets = targetsFor(selected(changed));
      // A failed prerequisite can skip a target. Only its own Make exit can prove a pass.
      const batches = report ? targets.map(target => [target]) : targets.length ? [targets] : [];
      for (const batch of batches) {
        if (authorized && !authorized()) return;
        const result = spawnSync('make', ['-f', 'Makefile', '-k', ...batch], {
          stdio: report ? ['ignore', 'pipe', 'pipe'] : 'inherit', encoding: 'utf8', maxBuffer: 4096 * 1024,
          env: { ...process.env, STANDARDS_WATCH_CACHE: cache },
        });
        if (result.error) throw result.error;
        if (report) {
          process.stdout.write(result.stdout);
          process.stderr.write(result.stderr);
          outcomes.set(batch[0], result.status === 0 ? null : locationsOf(result));
        }
        console.log(result.status === 0 ? 'Fast checks passed.' : 'Fast checks failed.');
      }
      if (report) {
        if (!authorized()) return;
        if (stamp(root) !== version) continue;
        // A check stays failed until that same target succeeds on stable input.
        for (const [target, locations] of outcomes) {
          if (locations === null) failures.delete(target);
          else failures.set(target, locations);
        }
        writePrivate(report, {
          version, ok: failures.size === 0, targets: [...failures.keys()],
          locations: [...new Set([...failures.values()].flat())].slice(0, 8),
        });
      }
    }
    before = after;
    await setTimeout(1000);
  }
}

if (process.argv[2] === '--watch') await watch();
else if (process.argv[2] === '--staged') staged();
else if (process.argv[2] === '--base') console.log(comparisonBase('.'));
else if (process.argv[2] !== '--managed-watch') list();
