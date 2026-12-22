import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, lstatSync, readFileSync, realpathSync } from 'node:fs';
import { isAbsolute, join, resolve } from 'node:path';
import { matches } from './rules.ts';

const hash = (data: Buffer | string) => createHash('sha256').update(data).digest('hex');
function git(root: string, ...args: string[]): Buffer {
  return execFileSync('git', ['-C', root, ...args], { maxBuffer: 32 * 1024 * 1024, timeout: 15_000, stdio: ['ignore', 'pipe', 'pipe'] });
}
const names = (raw: Buffer) => raw.toString('utf8').split('\0').filter(Boolean);
// Use the same fork point for the path report, lint tools and Pi receipts.
export function comparisonBase(root: string, requested = process.env.CHECK_BASE): string {
  const branch = git(root, 'branch', '--show-current').toString().trim();
  const ref = requested || (branch
    ? git(root, 'config', '--get', '--default', 'origin/main', `branch.${branch}.gh-merge-base`).toString().trim()
    : 'origin/main');
  const target = git(root, 'rev-parse', '--verify', '--end-of-options', ref + '^{commit}').toString().trim();
  return git(root, 'merge-base', target, 'HEAD').toString().trim();
}

export function worktrees(root: string): string[] {
  const entries = git(root, 'worktree', 'list', '--porcelain').toString('utf8').split('\n');
  return entries.filter(line => line.startsWith('worktree ')).map(line => line.slice(9)).filter(existsSync).map(realpathSync);
}
export function identity(root: string): { root: string; gitdir: string; common: string } {
  const canonical = realpathSync(git(root, 'rev-parse', '--show-toplevel').toString().trim());
  const gitdir = realpathSync(resolve(root, git(root, 'rev-parse', '--path-format=absolute', '--git-dir').toString().trim()));
  const common = realpathSync(resolve(root, git(root, 'rev-parse', '--path-format=absolute', '--git-common-dir').toString().trim()));
  if (!isAbsolute(gitdir)) throw new Error('Cannot identify Git private directory');
  return { root: canonical, gitdir, common };
}
function dirty(root: string): Set<string> {
  const raw = names(git(root, 'status', '--porcelain=v1', '-z', '--untracked-files=all'));
  const out = new Set<string>();
  for (let i = 0; i < raw.length; i++) {
    const row = raw[i];
    const code = row.slice(0, 2);
    out.add(row.slice(3));
    if (code.includes('R') || code.includes('C')) out.add(raw[++i]);
  }
  return out;
}
function fileHash(root: string, path: string): string {
  const full = join(root, path);
  let stat;
  try { stat = lstatSync(full); }
  catch (error) { if ((error as NodeJS.ErrnoException).code === 'ENOENT') return 'absent'; throw error; }
  if (stat.isSymbolicLink()) throw new Error('Relevant input is a symlink; cannot verify external content');
  if (!stat.isFile()) return 'non-file';
  return hash(readFileSync(full));
}
function indexHash(root: string, path: string): string { return hash(git(root, 'ls-files', '--stage', '-z', '--', path)); }
export type Baseline = { root: string; common: string; head: string; dirty: Record<string, string> };
function signature(root: string, path: string): string { return hash(`${fileHash(root, path)}:${indexHash(root, path)}`); }
export function capture(root: string): Baseline {
  const id = identity(root);
  const previous: Record<string, string> = {};
  for (const path of dirty(id.root)) previous[path] = signature(id.root, path);
  return { root: id.root, common: id.common, head: git(root, 'rev-parse', 'HEAD').toString().trim(), dirty: previous };
}
export function createdBaseline(root: string): Baseline {
  const base = capture(root);
  const log = join(identity(root).gitdir, 'logs', 'HEAD');
  if (!existsSync(log)) throw new Error('New worktree has no initial HEAD reflog; cannot establish baseline');
  const first = readFileSync(log, 'utf8').split('\n')[0];
  const match = first.match(/^0{40} ([0-9a-f]{40}) /);
  if (!match) throw new Error('New worktree initial HEAD cannot be established');
  base.head = match[1];
  base.dirty = {};
  return base;
}
export function changes(base: Baseline): string[] {
  if (!existsSync(base.root) || identity(base.root).common !== base.common) throw new Error('Worktree missing or repository replaced');
  const now = dirty(base.root);
  const head = git(base.root, 'rev-parse', 'HEAD').toString().trim();
  const committed = names(git(base.root, 'diff', '--no-renames', '--name-only', '-z', base.head, head, '--'));
  const pending = [...new Set([...Object.keys(base.dirty), ...now])].filter(p => base.dirty[p] !== (now.has(p) ? signature(base.root, p) : undefined));
  return [...new Set([...committed, ...pending])].sort();
}
function indexEntries(root: string): Map<string, Buffer> {
  const raw = git(root, 'ls-files', '--stage', '-z');
  const entries = new Map<string, Buffer>();
  for (let start = 0; start < raw.length;) {
    const end = raw.indexOf(0, start);
    const tab = raw.indexOf(9, start);
    if (end < 0 || tab < start || tab >= end) throw new Error('Invalid Git index entry');
    const path = raw.subarray(tab + 1, end).toString('utf8');
    const row = raw.subarray(start, end + 1);
    const previous = entries.get(path);
    entries.set(path, previous ? Buffer.concat([previous, row]) : row);
    start = end + 1;
  }
  return entries;
}
export function fingerprint(root: string, patterns: string[], config: string, skillPath?: string): string {
  const index = indexEntries(root);
  const candidates = new Set([...names(git(root, 'ls-files', '--cached', '--others', '--exclude-standard', '-z')), ...names(git(root, 'ls-tree', '-r', '--name-only', '-z', 'HEAD'))]);
  const parts: string[] = [config, skillPath ?? ''];
  for (const path of [...candidates].filter(p => patterns.some(g => matches(g, p))).sort()) {
    parts.push(path, fileHash(root, path), hash(index.get(path) ?? Buffer.alloc(0)));
  }
  return hash(parts.join('\0'));
}
export function digest(data: string | Buffer) { return hash(data); }
