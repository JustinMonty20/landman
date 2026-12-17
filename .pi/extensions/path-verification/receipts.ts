import { mkdirSync, readFileSync, renameSync, writeFileSync, existsSync } from 'node:fs';
import { join } from 'node:path';
import type { Baseline } from './changes.ts';
import { identity, digest } from './changes.ts';

export type Receipt = { automatic?: boolean; comparisonBase?: string; preflightHash?: string; postflightHash?: string; commandRef?: string; commandHash?: string; cwd?: string; timeoutSeconds?: number; timedOut?: boolean; cancelled?: boolean; sourceFingerprint?: string; skillFingerprint?: string; state: 'pending' | 'running' | 'passed' | 'failed' | 'stale' | 'blocked' | 'skipped' | 'not-applicable'; fingerprint: string; configHash: string; skillHash?: string; worktree: string; common: string; checkKey: string; durationMs: number; exitCode?: number | null; reason: string; evidence: 'machine' | 'agent-reported' | 'user-exception'; outputHash?: string; at: string };
export type Saved = { baseline: Baseline; originalConfig: string; approvedConfig?: string; automaticApproval?: string; knownRoots?: string[]; baselines?: Record<string, Baseline>; baselineConfigs?: Record<string, string>; receipts: Record<string, Receipt>; continuation: { fingerprint: string; attempts: number } };
function directory(root: string) { return join(identity(root).gitdir, 'pi-path-verification'); }
function path(root: string, session: string) { return join(directory(root), `${digest(session)}.json`); }
export function load(root: string, session: string): Saved | undefined {
  const file = path(root, session);
  if (!existsSync(file)) return;
  const value = JSON.parse(readFileSync(file, 'utf8')) as Saved;
  if (value.baseline.root !== identity(root).root || value.baseline.common !== identity(root).common || typeof value.originalConfig !== 'string' || !value.receipts) throw new Error('Invalid baseline identity or state');
  return value;
}
export function save(root: string, session: string, value: Saved) {
  const dir = directory(root);
  mkdirSync(dir, { recursive: true, mode: 0o700 });
  const target = path(root, session), tmp = `${target}.${process.pid}.tmp`;
  writeFileSync(tmp, JSON.stringify(value), { mode: 0o600 });
  renameSync(tmp, target);
}
export function newState(base: Baseline, config: string): Saved {
  return { baseline: base, originalConfig: config, receipts: {}, continuation: { fingerprint: '', attempts: 0 } };
}
export function receiptState(receipt: Receipt | undefined, current: string, config: string, root: string): 'pending' | 'running' | 'passed' | 'failed' | 'stale' | 'blocked' | 'skipped' | 'not-applicable' {
  if (!receipt) return 'pending';
  if (receipt.worktree !== root || receipt.fingerprint !== current || receipt.configHash !== config) return 'stale';
  return receipt.state === 'running' ? 'blocked' : receipt.state;
}
