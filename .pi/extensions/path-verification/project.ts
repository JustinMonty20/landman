import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { identity, worktrees } from './changes.ts';
import {
  approvalPath, covered, healthy, permitted, policyHash, readProject, reportPath, stamp, worktreeId, writePrivate,
} from '../../../scripts/verification/project.mjs';

export type Grant = { version: number; common: string; active: string; activeId: string; tasks: string; excluded: string[]; policy: string };

export function proposal(root: string): Grant {
  const { common } = identity(root);
  const all = worktrees(root);
  const prior = readProject(common);
  const tasks = join(all[0], '.worktrees');
  return {
    version: 1, common, active: root, activeId: worktreeId(root), tasks, policy: policyHash(root),
    excluded: prior?.excluded ?? all.filter(candidate => candidate !== root).map(worktreeId),
  };
}

export function saveProposal(grant: Grant) {
  if (!permitted(grant, grant.active)) throw new Error('Verification code changed during confirmation');
  writePrivate(approvalPath(grant.common), grant);
}

export function revoke(common: string) {
  rmSync(approvalPath(common), { force: true });
}

export { readProject, stamp };
const readyFile = (dir: string) => join(dir, 'landman-ready.json');

export function projectStatus(root: string, grant?: Grant) {
  if (!grant || !covered(grant, root)) return 'off';
  try {
    if (!permitted(grant, root)) return 'expired';
  } catch { return 'expired'; }
  const { gitdir } = identity(root);
  const path = readyFile(gitdir);
  if (!existsSync(path)) return 'pending';
  const ready = JSON.parse(readFileSync(path, 'utf8'));
  if (ready.policy !== grant.policy || ready.root !== root) return 'pending';
  try {
    return existsSync(join(gitdir, 'landman-guard.mjs')) && healthy(root) ? 'on' : 'repair';
  } catch { return 'repair'; }
}

async function install(root: string, guard: string, repair: boolean, signal?: AbortSignal) {
  signal?.throwIfAborted();
  const env: NodeJS.ProcessEnv = {};
  for (const key of ['HOME', 'PATH', 'USER', 'LOGNAME', 'XDG_RUNTIME_DIR', 'XDG_CONFIG_HOME', 'DBUS_SESSION_BUS_ADDRESS']) {
    if (process.env[key]) env[key] = process.env[key];
  }
  const child = spawn('node', [guard, repair ? '--repair' : '--setup'], {
    cwd: root, env, stdio: 'ignore', detached: true,
  });
  const stop = () => {
    if (!child.pid) return;
    try { process.kill(-child.pid, 'SIGKILL'); } catch { child.kill(); }
  };
  const timeout = setTimeout(stop, 900_000);
  signal?.addEventListener('abort', stop, { once: true });
  try {
    const code = await new Promise<number | null>((resolve, reject) => {
      child.once('error', reject);
      child.once('close', resolve);
    });
    if (code !== 0 || signal?.aborted) throw new Error('Setup failed or cancelled. Check dependencies and local hook settings.');
  } finally {
    clearTimeout(timeout);
    signal?.removeEventListener('abort', stop);
  }
}

export async function prepare(root: string, grant: Grant, signal?: AbortSignal) {
  const { gitdir } = identity(root);
  const lock = join(gitdir, 'landman-setup.lock');
  // A parent and its child can discover the same new worktree at the same time.
  for (let i = 0; existsSync(lock) && i < 900; i++) await delay(1000, undefined, { signal });
  mkdirSync(lock, { mode: 0o700 });
  try {
    const current = () => {
      const latest = readProject(grant.common);
      if (latest?.policy !== grant.policy || !permitted(latest, root)) throw new Error('Project approval changed');
      return projectStatus(root, latest);
    };
    const state = current();
    if (state === 'on') return;
    const guard = join(gitdir, 'landman-guard.mjs');
    const program = readFileSync(join(root, 'scripts/verification/project.mjs'));
    const tmp = join(lock, 'guard');
    writeFileSync(tmp, program, { mode: 0o600 });
    renameSync(tmp, guard);
    current();
    await install(root, guard, state === 'repair', signal);
    current();
    writePrivate(readyFile(gitdir), { root, policy: grant.policy });
    if (current() !== 'on') throw new Error('Managed hook or service not active');
  } finally {
    rmSync(lock, { recursive: true, force: true });
  }
}

// Accept only the watcher's fixed target names and source locations. Never forward command output.
export async function feedback(root: string, version: string, signal: AbortSignal) {
  const path = reportPath(root);
  for (let i = 0; i < 360; i++) {
    if (existsSync(path)) {
      const report = JSON.parse(readFileSync(path, 'utf8'));
      if (report.version === version) {
        if (stamp(root) !== version) break;
        if (report.ok === true) return '';
        const targets = report.targets.filter((s: string) => /^check-[a-z-]+$/.test(s)).slice(0, 8);
        const locations = report.locations.filter((s: string) => /^[a-zA-Z0-9_./-]{1,160}:\d+(?::\d+)?$/.test(s)).slice(0, 8);
        return `Fast checks failed in ${root}: ${targets.join(', ')}. ${locations.join(', ')} Fix the errors before completion.`;
      }
    }
    await delay(250, undefined, { signal });
  }
  return `Fast checks incomplete in ${root}. Check the user service or run the relevant checks directly.`;
}
