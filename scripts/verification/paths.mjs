import { execFileSync, spawnSync } from 'node:child_process';
import { lstatSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout } from 'node:timers/promises';
import { comparisonBase } from '../../.pi/extensions/path-verification/changes.ts';
import { applicable, parseRules, plan } from '../../.pi/extensions/path-verification/rules.ts';

const git = (...args) => execFileSync('git', args, { encoding: 'utf8' }).split('\0').filter(Boolean);

function selected(paths) {
  const rules = parseRules(JSON.parse(readFileSync('.pi/verification-rules.json', 'utf8')));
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

function snapshot() {
  const files = git('ls-files', '--cached', '--others', '--exclude-standard', '-z');
  return new Map(files.map(path => {
    const stat = lstatSync(path, { bigint: true, throwIfNoEntry: false });
    return [path, stat?.ctimeNs ?? null];
  }));
}

// Watch mode runs only the fast subset. It cannot approve rules or issue Pi receipts.
const fast = new Map([
  ['make check-go', 'check-source'],
  ['make check-standards', 'check-standards-watch'],
  ['make check-ui', 'check-ui'],
  ['make check-scripts', 'check-scripts'],
  ['make check-paths', 'check-paths'],
  ['make check-lint', 'check-lint-fast'],
]);

async function watch() {
  const dir = mkdtempSync(join(tmpdir(), 'landman-watch-'));
  const cache = join(dir, 'base.json');
  process.once('exit', () => rmSync(dir, { recursive: true, force: true }));
  process.once('SIGTERM', () => process.exit(143));
  process.once('SIGINT', () => process.exit(130));
  let before = new Map();
  for (;;) {
    const after = snapshot();
    const paths = new Set([...before.keys(), ...after.keys()]);
    const changed = [...paths].filter(p => before.get(p) !== after.get(p));
    before = after;
    if (changed.length) {
      if (changed.some(p => p.startsWith('scripts/verification/') || p === 'Makefile')) {
        rmSync(cache, { force: true });
      }
      const targets = selected(changed).map(({ check }) => fast.get(check.command)).filter(Boolean);
      if (targets.length) {
        const result = spawnSync('make', ['-k', ...new Set(targets)], {
          stdio: 'inherit', env: { ...process.env, STANDARDS_WATCH_CACHE: cache },
        });
        if (result.error) throw result.error;
        console.log(result.status === 0 ? 'Fast checks passed.' : 'Fast checks failed.');
      }
    }
    await setTimeout(1000);
  }
}

if (process.argv[2] === '--watch') await watch();
else if (process.argv[2] === '--base') console.log(comparisonBase('.'));
else list();
