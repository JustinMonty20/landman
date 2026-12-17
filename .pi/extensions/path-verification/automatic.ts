import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { chmodSync, mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { Check } from './rules.ts';
import type { Execution } from './verification.ts';

const targets = new Set([
  'check-go', 'check-db', 'check-ui', 'check-browser', 'check-scripts',
  'check-paths', 'check-standards', 'check-lint',
]);

export function automaticTarget(check: Check): string | undefined {
  if (check.type !== 'command' || check.cwd !== '.') return;
  const target = check.command.slice(5);
  if (targets.has(target) && check.command === 'make ' + target) return target;
}

// Go creates read-only module directories. Do not follow symlinks out of the temporary home.
export function removeRunnerHome(home: string) {
  const remove = () => rmSync(home, { recursive: true, force: true });
  try { remove(); }
  catch (e) {
    if ((e as NodeJS.ErrnoException).code !== 'EACCES') throw e;
    function unlock(dir: string) {
      chmodSync(dir, 0o700);
      for (const entry of readdirSync(dir, { withFileTypes: true })) {
        if (entry.isDirectory()) unlock(join(dir, entry.name));
      }
    }
    unlock(home);
    remove();
  }
}

// This separate, operator-approved runner cannot execute shell text or skill commands.
export async function runAutomatic(root: string, target: string, seconds: number,
                                   base?: string, signal?: AbortSignal): Promise<Execution> {
  if (!targets.has(target)) throw new Error('Unknown automatic verification target');
  const home = mkdtempSync(join(tmpdir(), 'pi-automatic-'));
  const started = Date.now();
  const hash = createHash('sha256');
  try {
    signal?.throwIfAborted();
    const child = spawn('make', ['-f', 'Makefile', target], {
      cwd: root, detached: true, stdio: ['ignore', 'pipe', 'pipe'],
      env: {
        PATH: process.env.PATH, HOME: home, CHECKPOINT_DISABLE: '1',
        AWS_EC2_METADATA_DISABLED: 'true', TF_INPUT: '0',
        ...(base ? { CHECK_BASE: base } : {}),
      },
    });
    child.stdout.on('data', chunk => hash.update(chunk));
    child.stderr.on('data', chunk => hash.update(chunk));
    let timedOut = false;
    let stopped = false;
    let escalation: ReturnType<typeof setTimeout> | undefined;
    const send = (name: NodeJS.Signals) => {
      if (!child.pid) return;
      try { process.kill(-child.pid, name); }
      catch (e) { if ((e as NodeJS.ErrnoException).code !== 'ESRCH') child.kill(name); }
    };
    const stop = () => {
      if (stopped) return;
      stopped = true;
      // Let the Python database runner remove its own disposable containers.
      send('SIGINT');
      escalation = setTimeout(() => send('SIGKILL'), 5000);
    };
    const timer = setTimeout(() => { timedOut = true; stop(); }, seconds * 1000);
    signal?.addEventListener('abort', stop, {once:true});
    try {
      const exit = await new Promise<number | null>((resolve, reject) => {
        child.once('error', reject);
        child.once('close', resolve);
      });
      return {
        isError: exit !== 0 || stopped, exitCode: exit ?? undefined,
        aborted: !!signal?.aborted, timedOut, changed: false,
        durationMs: Date.now() - started, outputHash: hash.digest('hex'),
      };
    } finally {
      clearTimeout(timer);
      clearTimeout(escalation);
      if (stopped) send('SIGKILL');
      signal?.removeEventListener('abort', stop);
    }
  } finally {
    removeRunnerHome(home);
  }
}
