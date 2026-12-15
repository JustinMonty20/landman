import type { Receipt } from './receipts.ts';

export function nextContinuation(previous: { fingerprint: string; attempts: number }, fingerprint: string): { fingerprint: string; attempts: number; continue: boolean } {
  const attempts = previous.fingerprint === fingerprint ? previous.attempts : 0;
  return { fingerprint, attempts: Math.min(attempts + 1, 1), continue: attempts < 1 };
}

export type Execution = { isError: boolean; exitCode?: number; aborted: boolean; timedOut?: boolean; changed: boolean; durationMs: number; outputHash: string };
export function complete(input: Execution, source: Omit<Receipt, 'state' | 'durationMs' | 'exitCode' | 'reason' | 'evidence' | 'outputHash' | 'at'>, skill: boolean): Receipt {
  const state = input.changed ? 'stale' : input.isError || input.aborted || input.exitCode !== 0 ? 'failed' : skill ? 'blocked' : 'passed';
  const reason = input.changed ? 'Inputs changed during execution' : input.aborted ? 'Cancelled' : input.timedOut ? 'Timed out' : input.exitCode === undefined ? 'No exit marker (timeout, cancellation, or permission block)' : input.exitCode !== 0 ? `Exit ${input.exitCode}` : input.isError ? 'Tool permission or execution error' : skill ? 'Runner passed; postflight pending' : 'Command passed';
  return { ...source, state, durationMs: input.durationMs, exitCode: input.exitCode ?? null, reason, evidence: 'machine', outputHash: input.outputHash, at: new Date().toISOString() };
}
