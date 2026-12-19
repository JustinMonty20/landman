// The installer copies this gate outside the checkout. Check policy before loading project code.
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash, randomUUID } from 'node:crypto';
import { existsSync, lstatSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';

const git = (root, ...args) => execFileSync('git', ['-C', root, ...args], {
  encoding: 'utf8', timeout: 15000, maxBuffer: 32 * 1024 * 1024, stdio: ['ignore','pipe','ignore'],
});
const hash = data => createHash('sha256').update(data).digest('hex');
const privateDir = root => realpathSync(git(root, 'rev-parse', '--absolute-git-dir').trimEnd());
const commonDir = root => realpathSync(git(root, 'rev-parse', '--path-format=absolute', '--git-common-dir').trimEnd());
export const approvalPath = common => join(common, 'landman-verification.json');
export const reportPath = root => join(privateDir(root), 'landman-fast.json');

export function writePrivate(path, data) {
  const tmp = path + '.' + randomUUID();
  writeFileSync(tmp, JSON.stringify(data), { flag: 'wx', mode: 0o600 });
  renameSync(tmp, path);
}

export function readProject(common) {
  const path = approvalPath(common);
  if (!existsSync(path)) return;
  const stat = lstatSync(path);
  if (!stat.isFile() || stat.uid !== process.getuid() || (stat.mode & 0o077)) {
    throw new Error('Unsafe project approval file');
  }
  const grant = JSON.parse(readFileSync(path, 'utf8'));
  if (grant.version !== 1 || grant.common !== common || !Array.isArray(grant.excluded)) {
    throw new Error('Invalid project approval');
  }
  return grant;
}

// The private Git directory survives a worktree move. Its creation time distinguishes reuse.
export function worktreeId(root) {
  const dir = privateDir(root);
  return hash(JSON.stringify([dir, lstatSync(dir, { bigint: true }).birthtimeNs.toString()]));
}

export function covered(grant, root) {
  if (!grant) return false;
  if (root === grant.active) return worktreeId(root) === grant.activeId;
  return dirname(root) === grant.tasks && !grant.excluded.includes(worktreeId(root));
}

export function healthy(root) {
  const hook = join(privateDir(root), 'landman-local-checks-hooks/pre-commit');
  const effective = git(root, 'rev-parse', '--path-format=absolute', '--git-path', 'hooks/pre-commit').trimEnd();
  if (effective !== hook || !(lstatSync(hook).mode & 0o111) || realpathSync(hook) !== hook) return false;
  const unit = 'landman-local-checks-' + hash(root).slice(0, 20) + '.service';
  return ['is-active', 'is-enabled'].every(action =>
    spawnSync('systemctl', ['--user', action, '--quiet', unit], {cwd:root, timeout:5000, stdio:'ignore'}).status === 0);
}

// Bind the index and the files on disk, including ignored runner overrides. Application
// sources and test inputs are not the policy: the operator must trust the project itself.
const inputs = [
  'Makefile', 'GNUmakefile', 'makefile', 'go.mod', 'go.sum', 'go.work', 'go.work.sum',
  '.pi/verification-rules.json', '.pi/extensions/path-verification', 'scripts/verification',
  '.github/scripts', 'test/fixtures/path-verification-provider.ts', '.npmrc', 'ui/.npmrc',
  'ui/package.json', 'ui/package-lock.json', 'ui/npm-shrinkwrap.json', 'ui/scripts',
  ':(glob)ui/*config.*', 'ui/tsconfig*.json', 'package.json', 'package-lock.json',
];

export function policyHash(root) {
  const index = git(root, 'ls-files', '--stage', '-z', '--', ...inputs);
  const files = git(root, 'ls-files', '--cached', '--others', '-z', '--', ...inputs);
  const sum = createHash('sha256').update(index);
  for (const file of files.split('\0').filter(Boolean).sort()) {
    if (file.includes('/__pycache__/') && file.endsWith('.pyc')) continue;
    const path = join(root, file);
    const stat = lstatSync(path);
    if (!stat.isFile() || realpathSync(path) !== path) throw new Error('Unsafe verification input: ' + file);
    sum.update(JSON.stringify([file, stat.mode & 0o111, hash(readFileSync(path))]));
  }
  return sum.digest('hex');
}

export function permitted(grant, root) {
  return covered(grant, root) && commonDir(root) === grant.common && policyHash(root) === grant.policy;
}

export function snapshot(root) {
  const names = git(root, 'ls-files', '--cached', '--others', '--exclude-standard', '-z');
  return new Map(names.split('\0').filter(Boolean).map(path => {
    const stat = lstatSync(join(root, path), { bigint: true, throwIfNoEntry: false });
    return [path, stat?.ctimeNs.toString() ?? null];
  }));
}

export function stamp(root, files = snapshot(root)) {
  return hash(JSON.stringify([...files].sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0)));
}

async function launch() {
  const root = realpathSync(process.cwd());
  const common = commonDir(root);
  const authorized = () => permitted(readProject(common), root);
  if (process.argv[2] === '--setup' || process.argv[2] === '--repair') {
    if (!authorized()) throw new Error('Setup requires current project approval.');
    const [program, ...args] = process.argv[2] === '--setup'
      ? ['bash', 'scripts/verification/setup.sh', '--managed']
      : ['python3', 'scripts/verification/local_checks.py', 'install', '--managed'];
    const result = spawnSync(program, args, { cwd:root, stdio:'inherit' });
    process.exitCode = result.status ?? 1;
    return;
  }
  if (process.argv[2] === '--check') {
    if (!authorized()) throw new Error('Verification policy not approved. Use /verify-trust --project in Pi.');
    return;
  }
  if (process.argv[2] !== '--managed-watch') throw new Error('Unknown verification mode');
  while (!authorized()) await delay(2000);
  const initial = policyHash(root);
  const { watch } = await import(pathToFileURL(join(root, 'scripts/verification/paths.mjs')).href);
  await watch(() => authorized() && readProject(common)?.policy === initial);
  // Restart from the private copy. Wait there until policy matches again.
  process.exitCode = 1;
}

if (basename(process.argv[1] ?? '') === 'landman-guard.mjs' && pathToFileURL(process.argv[1]).href === import.meta.url) {
  launch().catch(error => { console.error(error.message); process.exitCode = 1; });
}
