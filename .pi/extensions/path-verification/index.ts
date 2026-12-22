import type { ExtensionAPI, ExtensionContext } from '@earendil-works/pi-coding-agent';
import { CONFIG_DIR_NAME } from '@earendil-works/pi-coding-agent';
import { Type } from 'typebox';
import { readFileSync, existsSync, mkdtempSync, realpathSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve, relative, isAbsolute } from 'node:path';
import { randomBytes } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { capture, comparisonBase, createdBaseline, changes, digest, fingerprint, identity, worktrees } from './changes.ts';
import { applicable, parseRules, plan, type Check } from './rules.ts';
import { load, newState, receiptState, save, type Receipt, type Saved } from './receipts.ts';
import { automaticTarget, removeRunnerHome, runAutomatic } from './automatic.ts';
import { feedback, prepare, projectStatus, proposal, readProject, revoke, saveProposal, stamp } from './project.ts';
import { complete, nextContinuation } from './verification.ts';

type Item = ReturnType<typeof plan>[number];
type Snapshot = { project?: string; root: string; state: Saved; config: string; configHash: string; items: (Item & { comparisonBase?: string; fingerprint: string; sourceFingerprint: string; skillFingerprint?: string; state: string; receipt?: Receipt; skillText?: string })[]; changed: string[]; issue?: string };
const quote = (s: string) => `'${s.replaceAll("'", "'\\''")}'`;
const configFile = (root: string) => join(root, CONFIG_DIR_NAME, 'verification-rules.json');
function branch(root: string) {
  try { return execFileSync('git', ['-C', root, 'symbolic-ref', '-q', '--short', 'HEAD'], { encoding: 'utf8', timeout: 5000, stdio: ['ignore','pipe','ignore'] }).trim(); }
  catch (error) {
    if ((error as {status?: number}).status !== 1) throw error;
    return `DETACHED:${execFileSync('git', ['-C', root, 'rev-parse', 'HEAD'], { encoding:'utf8', timeout:5000 }).trim()}`;
  }
}
function config(root: string) {
  try { return readFileSync(configFile(root), 'utf8'); }
  catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return '';
    throw error;
  }
}
// Only absence is an approvable identity, never an unreadable or unsafe skill.
class UnavailableSkill extends Error {}
function skillPath(path: string, name: string): string {
  try { return realpathSync(path); }
  catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') throw new UnavailableSkill(`Missing Pi-discovered skill ${name}; reload Pi after installing it`);
    throw error;
  }
}
// Pi's command registry is the authority for skill discovery. Project-local files
// follow the corresponding worktree; external/user/package skills remain canonical.
function skill(pi: ExtensionAPI, name: string, root: string, sessionRoot: string) {
  const found = pi.getCommands().find(command => command.source === 'skill' && command.name === `skill:${name}`);
  if (!found) throw new UnavailableSkill(`Missing Pi-discovered skill ${name}; reload Pi after installing it`);
  if (!found.sourceInfo?.path) throw new Error(`Pi-discovered skill ${name} lacks source path`);
  const source = skillPath(found.sourceInfo.path, name);
  const local = source.startsWith(sessionRoot + '/') ? relative(sessionRoot, source) : undefined;
  const target = local ? join(root, local) : source;
  const canonical = skillPath(target, name);
  if (local && !canonical.startsWith(root + '/')) throw new Error(`Skill ${name} escapes target worktree`);
  return { text: readFileSync(canonical, 'utf8'), path: canonical };
}
function approval(pi: ExtensionAPI, root: string, source: string, sessionRoot: string) {
  const parsed = parseRules(JSON.parse(source));
  const checks = parsed.rules.flatMap(rule => rule.checks).filter((check): check is Extract<Check, {type:'skill'}> => check.type === 'skill');
  const dependencies = checks.flatMap(check => check.dependencies);
  const discovered = [...new Set(checks.map(check => check.name))].sort().map(name => {
    try {
      const found = skill(pi, name, root, sessionRoot);
      return [name, 'available', found.path, digest(found.text)];
    } catch (error) {
      if (error instanceof UnavailableSkill) return [name, 'unavailable'];
      throw error;
    }
  });
  return digest(JSON.stringify([digest(source), branch(root), fingerprint(root, dependencies, ''), discovered]));
}
export default function (pi: ExtensionAPI) {
  let roots = new Map<string, Saved>();
  const running = new Set<string>();
  let session = '';
  let sessionRoot = '';
  let fault = '';
  let initialized = false;
  let lastDetail = 'WAIT: initialize verification';
  const id = (ctx: ExtensionContext) => ctx.sessionManager.getSessionFile() ?? ctx.sessionManager.getSessionId();
  function initialize(ctx: ExtensionContext) {
    if (!ctx.isProjectTrusted()) throw new Error('Project not trusted; verification extension cannot authorize rules');
    session = id(ctx);
    const all = worktrees(ctx.cwd);
    const thisRoot = identity(ctx.cwd).root;
    sessionRoot = thisRoot;
    if (!all.includes(thisRoot)) all.push(thisRoot);
    roots = new Map();
    running.clear();
    const existing = load(thisRoot, session);
    for (const root of existing?.knownRoots ?? []) if (!all.includes(root)) throw new Error('Session worktree missing: ' + root);
    const primary = existing ?? newState(capture(thisRoot), digest(config(thisRoot)));
    roots.set(thisRoot, primary);
    primary.baselines ??= {};
    primary.baselineConfigs ??= {};
    for (const root of all) if (root !== thisRoot) {
      const saved = load(root, session);
      if (primary.baselines[root] && !primary.baselineConfigs[root] && !saved) throw new Error('Saved secondary baseline lacks original policy identity: ' + root);
      const base = primary.baselines[root] ?? capture(root);
      primary.baselines[root] = base;
      primary.baselineConfigs[root] ??= saved?.originalConfig ?? digest(config(root));
      roots.set(root, saved ?? newState(base, primary.baselineConfigs[root]));
    }
    primary.knownRoots = [...new Set([...(primary.knownRoots ?? []), ...all])];
    save(thisRoot, session, primary);
    initialized = true;
  }
  function baselineConfig(root: string, head: string): string {
    try { return execFileSync('git', ['-C', root, 'show', `${head}:${CONFIG_DIR_NAME}/verification-rules.json`], { encoding: 'utf8', timeout: 5000, stdio: ['ignore','pipe','ignore'] }); }
    catch (error) { if ((error as {status?: number}).status === 128) return ''; throw error; }
  }
  function discover(ctx: ExtensionContext) {
    for (const root of worktrees(ctx.cwd)) if (!roots.has(root)) {
      // A new worktree may already have changed in the same bash invocation.
      // Treat every dirty file as session work instead of silently absorbing it.
      const base = createdBaseline(root);
      const state = load(root, session) ?? newState(base, digest(baselineConfig(root, base.head)));
      roots.set(root, state);
      const current = roots.get(sessionRoot);
      if (current) { current.knownRoots = [...new Set([...(current.knownRoots ?? []), root])]; (current.baselines ??= {})[root] = base; (current.baselineConfigs ??= {})[root] = state.originalConfig; save(sessionRoot, session, current); }
    }
    for (const root of roots.keys()) if (!existsSync(root)) throw new Error('Session worktree missing: ' + root);
  }
  function inspect(piCtx: ExtensionContext): Snapshot[] {
    if (!initialized) throw new Error('Worktree baseline initialization incomplete');
    discover(piCtx);
    const grant = readProject(roots.get(sessionRoot)!.baseline.common);
    return [...roots].map(([root, state]) => {
      const project = projectStatus(root, grant);
      const source = config(root);
      const configHash = digest(source);
      const changed = changes(state.baseline);
      if (!source) {
        const removedPolicy = state.originalConfig !== digest('');
        const relevant = root !== sessionRoot && !removedPolicy && changed.length > 0 && applicable(parseRules(JSON.parse(config(sessionRoot))), changed).length > 0;
        if (root === sessionRoot || removedPolicy || relevant) return { root, state, config: source, configHash, items: [], changed, issue: 'Rules config missing for relevant changes or removed since baseline' };
        return { root, state, config: source, configHash, items: [], changed: [] };
      }
      const parsed = parseRules(JSON.parse(source));
      const selected = applicable(parsed, changed);
      let approved = false;
      let trustIssue = '';
      try { approved = !!state.approvedConfig && state.approvedConfig === approval(pi, root, source, sessionRoot); }
      catch (error) { trustIssue = (error as Error).message; }
      const trusted = !trustIssue && ((!selected.length && configHash === state.originalConfig) || approved || project === 'on');
      if (project === 'expired' && (root === sessionRoot || changed.length)) trustIssue = 'Project verification code changed. Review it before /verify-trust --project.';
      if (project === 'repair') trustIssue = 'Managed service or hook inactive. Use /verify-project retry.';
      if (project === 'pending') trustIssue = setupErrors.get(root) ?? 'Project setup pending';
      let base: string | undefined;
      const items = plan(selected).map(entry => {
        const check = entry.check;
        let skillText: string | undefined;
        let skillIdentity: string | undefined;
        let skillIssue = '';
        if (check.type === 'skill') {
          try { const discovered = skill(pi, check.name, root, sessionRoot); skillText = discovered.text; skillIdentity = discovered.path; }
          catch (error) {
            if (!(error instanceof UnavailableSkill)) throw error;
            skillIssue = error.message;
          }
        }
        const skillFingerprint = skillText === undefined ? undefined : digest(JSON.stringify([skillIdentity, skillText]));
        const compare = check.type === 'command' && check.compareBase;
        if (compare) base ??= comparisonBase(root, root === sessionRoot ? process.env.CHECK_BASE : '');
        const comparison = compare ? base : undefined;
        const sourceFingerprint = fingerprint(root, entry.inputs, comparison ?? '');
        const policy = project === 'on' ? digest(configHash + ':' + grant.policy) : configHash;
        const fp = fingerprint(root, [...entry.inputs, ...(check.type === 'skill' ? check.dependencies : [])],
          comparison ? digest(policy + ':' + comparison) : policy, skillFingerprint);
        const receipt = state.receipts[entry.key];
        const blocked = !trusted || trustIssue || skillIssue || (check.type === 'skill' && !check.runner) ||
          (project === 'on' && !approved && !automaticTarget(check));
        const active = receipt?.state === 'running' && running.has(`${root}:${entry.key}`);
        return { ...entry, comparisonBase: comparison, fingerprint: fp, sourceFingerprint, skillFingerprint,
          skillText, receipt, state: blocked ? 'blocked' : active ? 'running' : receiptState(receipt, fp, configHash, root) };
      });
      return { root, state, project, config: source, configHash, items, changed, issue: trustIssue || (trusted ? undefined : 'Executable rules not explicitly trusted for this branch and content hash') };
    });
  }
  function render(snapshots: Snapshot[], full = false) {
    const lines: string[] = [];
    for (const s of snapshots) {
      if (s.issue) lines.push(`BLOCK ${s.root}: ${s.issue}`);
      if (!s.changed.length && !s.issue && s.root !== sessionRoot) continue;
      if (!full && !s.items.length) continue;
      lines.push(`${s.root}: ${s.changed.length} changed path(s), ${s.items.length} check(s)${s.items.length ? '' : ' NOT APPLICABLE'}`);
      if (full) {
        const status = s.project === 'on' ? 'on (project)' : !s.state.automaticApproval ? 'off'
          : s.issue || automaticKey(s) !== s.state.automaticApproval ? 'expired' : 'on';
        lines.push('Automatic Make checks: ' + status, `Changes: ${s.changed.join(', ') || '(none)'}`);
      }
      for (const item of s.items) lines.push(`${item.required ? 'REQUIRED' : 'ADVISORY'} ${item.state.toUpperCase()} ${item.rules.join(',')} ${item.check.type === 'skill' ? `skill ${item.check.name} (agent-reported review + machine runner)` : `command ${item.key}${automaticTarget(item.check) ? " make " + automaticTarget(item.check) : ""}`} ${item.check.type === 'skill' && !item.skillText ? '(Pi-discovered skill unavailable)' : ''} ${item.receipt ? `${item.receipt.durationMs}ms ${item.receipt.evidence} ${item.receipt.reason}` : ''}`);
    }
    return lines.join('\n') || 'NOT APPLICABLE: no matching changes';
  }
  function refresh(ctx: ExtensionContext) {
    if (!initialized && fault) {
      if (ctx.hasUI) ctx.ui.setStatus('path-verification', 'verify BLOCK (baseline error)');
      return [];
    }
    try {
      fault = '';
      const snapshots = inspect(ctx);
      lastDetail = render(snapshots, true);
      const items = snapshots.flatMap(s => s.items);
      const pass = items.filter(i => i.state === 'passed').length;
      const wait = items.filter(i => i.state !== 'passed' && i.required).length;
      const blocked = snapshots.some(s => !!s.issue);
      const advice = items.filter(i => i.state !== 'passed' && !i.required).length;
      if (ctx.hasUI) ctx.ui.setStatus('path-verification', `verify ${blocked ? 'BLOCK' : wait ? 'WAIT' : 'PASS'} ${pass}/${items.length} (${wait} required, ${advice} advisory pending)`);
      return snapshots;
    } catch (error) {
      fault = (error as Error).message;
      lastDetail = `BLOCK: ${fault}`;
      if (ctx.hasUI) ctx.ui.setStatus('path-verification', 'verify BLOCK (inspection error)');
      return [];
    }
  }
  function persist(s: Snapshot) { save(s.root, session, s.state); }
  const lastEdit = new Map<string, string>();
  const setupErrors = new Map<string, string>();
  async function prepareTasks(ctx: ExtensionContext, repair = false) {
    const snapshots = refresh(ctx);
    if (fault || !ctx.isProjectTrusted()) return snapshots;
    const grant = readProject(roots.get(sessionRoot)!.baseline.common);
    const needed = snapshots.filter(s => !setupErrors.has(s.root) &&
      (s.project === 'pending' || (repair && s.project === 'repair')));
    if (!grant || !needed.length) return snapshots;
    for (const s of needed) {
      if (ctx.signal?.aborted) break;
      if (ctx.hasUI) ctx.ui.setStatus('path-verification', 'Preparing checks in ' + s.root);
      try {
        await prepare(s.root, grant, ctx.signal);
      } catch (err) {
        setupErrors.set(s.root, (err as Error).message);
        if (ctx.hasUI) ctx.ui.notify('BLOCK: ' + s.root + ': ' + (err as Error).message, 'error');
      }
    }
    return refresh(ctx);
  }

  pi.on('session_start', async (_event, ctx) => {
    try {
      fault = ''; initialized = false;
      lastEdit.clear(); setupErrors.clear();
      initialize(ctx);
      for (const s of await prepareTasks(ctx)) {
        if (s.project === 'on') lastEdit.set(s.root, stamp(s.root));
      }
    } catch (e) {
      fault = (e as Error).message;
      lastDetail = `BLOCK: ${fault}`;
      if (ctx.hasUI) ctx.ui.setStatus('path-verification', 'verify BLOCK (baseline error)');
    }
  });
  pi.on('before_agent_start', (_event, ctx) => {
    const states = refresh(ctx);
    const pending = states.flatMap(s => s.items).filter(i => i.required && i.state !== 'passed');
    return { message: { customType: 'path-verification', content: pending.length || fault || states.some(s => s.issue) ? `Verification incomplete. ${fault || render(states)}\nWhen automatic Make checks are on, leave pending eligible checks for the final turn. Use path_verification with status/preflight/run/postflight for other checks. A runner result is not proof of the skill review. Never claim verified while required checks are incomplete.` : 'Verification status: required checks passed or not applicable. Recheck at settlement.', display: false } };
  });
  pi.on('tool_result', (_event, ctx) => { refresh(ctx); });
  // Pi clears the run's abort signal before agent_before_settle.
  pi.on('turn_end', async (event, ctx) => {
    if (event.outcome !== 'completed' || !ctx.signal || ctx.signal.aborted) return;
    const snapshots = await prepareTasks(ctx);
    if (event.toolResults.length) {
      const messages: string[] = [];
      for (const s of snapshots) {
        if (!s.changed.length || s.project === 'off' || !s.project) continue;
        const version = stamp(s.root);
        if (lastEdit.get(s.root) === version) continue;
        lastEdit.set(s.root, version);
        if (s.issue) messages.push('BLOCK: ' + s.root + ': ' + s.issue);
        else if (s.project === 'on' && s.items.length) {
          const message = await feedback(s.root, version, ctx.signal);
          if (message) messages.push(message);
        }
      }
      if (messages.length) return { entries: [...event.entries, {
        type: 'custom_message', customType: 'path-verification', content: messages.join('\n'), display: true,
      }] };
      return;
    }
    if (event.continue || event.message.stopReason !== 'stop') return;
    await finishChecks(ctx, snapshots);
  });
  function automaticKey(s: Snapshot) {
    return digest(JSON.stringify([s.root, s.state.approvedConfig, s.configHash,
      fingerprint(s.root, ['Makefile', 'scripts/verification/**', '.github/scripts/**',
        '.pi/extensions/path-verification/**', 'ui/package.json', 'ui/scripts/**'], '')]));
  }

  async function finishChecks(ctx: ExtensionContext, snapshots: Snapshot[]) {
    if (!ctx.isProjectTrusted()) return;
    for (const first of snapshots) {
      if (first.issue || (first.project !== 'on' && (!first.state.automaticApproval || !first.state.approvedConfig))) continue;
      for (const original of first.items) {
        const target = automaticTarget(original.check);
        if (!target || !original.required || !['pending', 'stale'].includes(original.state)) continue;
        const s = refresh(ctx).find(s => s.root === first.root);
        if (!s || s.issue || (s.project !== 'on' && s.state.automaticApproval !== automaticKey(s)) || ctx.signal?.aborted) break;
        const item = s.items.find(i => i.key === original.key);
        if (!item || item.fingerprint !== original.fingerprint || !['pending', 'stale'].includes(item.state)) continue;
        const check = item.check;
        if (check.type !== 'command') continue;
        const prior = item.receipt;
        if (prior && ['blocked', 'running', 'skipped'].includes(prior.state)) continue;
        if (prior?.state === 'failed' && prior.exitCode == null) continue;
        const source = {
          automatic: true, fingerprint: item.fingerprint, configHash: s.configHash,
          comparisonBase: item.comparisonBase, sourceFingerprint: item.sourceFingerprint,
          worktree: s.root, common: s.state.baseline.common, checkKey: item.key,
          commandRef: 'command:' + item.key, commandHash: digest(check.command),
          cwd: check.cwd, timeoutSeconds: check.timeoutSeconds,
        };
        s.state.receipts[item.key] = { ...source, state:'running', durationMs:0,
          reason:'Automatic check running', evidence:'machine', at:new Date().toISOString() };
        persist(s);
        if (ctx.hasUI) ctx.ui.setStatus('path-verification', 'Running ' + check.command);
        const result = await runAutomatic(s.root, target, check.timeoutSeconds, item.comparisonBase, ctx.signal);
        const after = refresh(ctx).find(next => next.root === s.root);
        result.changed = !after || !!after.issue || (after.project !== 'on' && after.state.automaticApproval !== automaticKey(after))
          || after.items.find(i => i.key === item.key)?.fingerprint !== item.fingerprint;
        const receipt = complete(result, { ...source, timedOut: result.timedOut, cancelled: result.aborted }, false);
        s.state.receipts[item.key] = receipt;
        persist(s);
        if (ctx.hasUI) ctx.ui.notify(check.command + ': ' + receipt.reason, receipt.state === 'passed' ? 'info' : 'error');
        if (result.changed || result.aborted || result.timedOut) break;
      }
    }
  }
  pi.on('agent_before_settle', async (event, ctx) => {
    try {
    const snapshots = refresh(ctx);
    const incomplete = fault || snapshots.some(s => s.issue || s.items.some(i => i.required && i.state !== 'passed'));
    if (!incomplete) return;
    const current = roots.get(sessionRoot);
    if (!current) return { entries: [...event.entries, { type: 'custom_message', customType: 'path-verification', content: `BLOCK: ${lastDetail}`, display: true }] };
    const detail = fault || render(snapshots);
    const actionable = snapshots.some(s => !s.issue && s.items.some(i => i.required && i.state !== 'passed' && i.state !== 'blocked'));
    if (fault || !actionable) return { entries: [...event.entries, {
      type: 'custom_message', customType: 'path-verification', content: `BLOCK: ${detail}`, display: true,
    }] };
    const fingerprintNow = digest(JSON.stringify(snapshots.map(s => [s.root, s.configHash, s.issue, s.items.map(i => [i.key, i.fingerprint])])));
    const next = nextContinuation(current.continuation, fingerprintNow);
    current.continuation = { fingerprint: next.fingerprint, attempts: next.attempts };
    if (!next.continue) {
      persist({ root: current.baseline.root, state: current, config: '', configHash: '', items: [], changed: [] });
      return { entries: [...event.entries, { type: 'custom_message', customType: 'path-verification', content: `BLOCK: verification incomplete; no further automatic retry. ${detail}`, display: true }] };
    }
    persist({ root: current.baseline.root, state: current, config: '', configHash: '', items: [], changed: [] });
    return { entries: [...event.entries, { type: 'custom_message', customType: 'path-verification', content: `Verification incomplete. Attempt outstanding checks or report a blocker; do not claim success. ${detail}`, display: true }], continue: true };
    } catch (error) {
      return { entries: [...event.entries, { type: 'custom_message', customType: 'path-verification', content: `BLOCK: verification handler failed: ${(error as Error).message}`, display: true }] };
    }
  });
  pi.on('agent_settled', (_event, ctx) => { refresh(ctx); });

  pi.registerCommand('verify-status', { description: 'Show path verification status', handler: (_args, ctx) => { refresh(ctx); ctx.ui.notify(lastDetail, fault ? 'error' : 'info'); } });
  pi.registerCommand('verify-rules', { description: 'Show configured rules, paths and commands for review', handler: (_args, ctx) => {
    const snapshots = refresh(ctx);
    if (fault) { ctx.ui.notify(lastDetail, 'error'); return; }
    const lines = snapshots.map(s => {
      if (!s.config) return `${s.root}: no rules file`;
      const rules = parseRules(JSON.parse(s.config)).rules.map(rule => `${rule.id}: paths ${JSON.stringify(rule.paths)} exclude ${JSON.stringify(rule.exclude)} inputs ${JSON.stringify(rule.inputs)} required ${rule.required} checks ${JSON.stringify(rule.checks)}`);
      return `${s.root}:\n${rules.join('\n') || '(no rules)'}`;
    });
    ctx.ui.notify(lines.join('\n') + `\n${lastDetail}`, 'info');
  } });
  pi.registerCommand('verify-project', { description: 'Inspect, retry or revoke shared verification: status|retry|off', handler: async (args, ctx) => {
    try {
      const { common } = identity(ctx.cwd);
      if (args.trim() === 'off') {
        if (!ctx.hasUI || !await ctx.ui.confirm('Revoke project verification?', 'Stop future managed checks and setup across this clone. Remove installed services and hooks separately.')) return;
        revoke(common);
        ctx.ui.notify('Approval revoked. Remove managed hooks and services with python3 scripts/verification/local_checks.py remove.', 'info');
      } else if (args.trim() === 'retry') {
        setupErrors.clear();
        await prepareTasks(ctx, true);
      } else if (args.trim() && args.trim() !== 'status') throw new Error('Use /verify-project status|retry|off');
      const grant = readProject(common);
      const snapshots = refresh(ctx);
      if (fault) throw new Error(fault);
      const states = snapshots.filter(s => s.project !== 'off').map(s => s.root + ': ' + s.project + (s.issue ? ' ' + s.issue : ''));
      ctx.ui.notify(grant ? ['Project verification: ' + grant.policy, ...states].join('\n') : 'Project verification off', 'info');
    } catch (e) { ctx.ui.notify('BLOCK: ' + (e as Error).message, 'error'); }
  } });
  pi.registerCommand('verify-trust', { description: 'Approve rules for a session worktree or --project for persistent automation', handler: async (args, ctx) => {
    try {
      discover(ctx);
      if (args.trim() === '--project') {
        if (!ctx.hasUI || !ctx.isProjectTrusted()) return;
        const grant = proposal(sessionRoot);
        const rules = parseRules(JSON.parse(config(sessionRoot)));
        const targets = plan(rules.rules).filter(i => i.required).map(i => automaticTarget(i.check)).filter(Boolean);
        if (!targets.length) throw new Error('No eligible Make targets');
        if (!await ctx.ui.confirm('Approve persistent verification outside Pi Bash permissions?',
          `Approve ${grant.policy} in ${sessionRoot} and new direct children of ${grant.tasks} in this clone? Exclude other existing worktrees. Run setup.sh, install tools, UI packages, Chromium, a user service and Git hook. Run fast checks and ${targets.join(', ')} across sessions and branches. This runs project code, including tests, with user access, network and Docker. Skills still require separate approval. Use /verify-project off to revoke.`)) return;
        saveProposal(grant);
        setupErrors.clear();
        const active = (await prepareTasks(ctx)).find(s => s.root === sessionRoot);
        if (active?.project !== 'on') throw new Error(active?.issue ?? 'Project setup incomplete');
        lastEdit.set(sessionRoot, stamp(sessionRoot));
        ctx.ui.notify('Project verification enabled. Use /verify-project status to inspect.', 'info');
        return;
      }
      const root = args.trim() ? realpathSync(args.trim()) : identity(ctx.cwd).root, state = roots.get(root);
      if (!state) throw new Error('Missing worktree baseline');
      const source = config(root);
      parseRules(JSON.parse(source));
      const key = approval(pi, root, source, sessionRoot);
      if (!ctx.hasUI || !await ctx.ui.confirm('Trust verification rules?', `Review ${root}/${CONFIG_DIR_NAME}/verification-rules.json and its executable commands and skills before approval. Approve policy and skill fingerprint ${digest(key).slice(0, 16)} on branch ${branch(root)}?`)) return;
      state.approvedConfig = key;
      save(root, session, state);
      refresh(ctx);
      ctx.ui.notify('Rules trusted for this content and branch only.', 'info');
    } catch(e) { ctx.ui.notify(`BLOCK: ${(e as Error).message}`, 'error'); }
  } });
  pi.registerCommand('verify-auto', { description: 'Automatic Make checks at completion: on|off [worktree]', handler: async (args, ctx) => {
    const request = /^(on|off)(?:\s+(.+))?$/.exec(args.trim());
    if (!request) { ctx.ui.notify('Use /verify-auto on|off [worktree]', 'error'); return; }
    const root = request[2] ? realpathSync(request[2]) : identity(ctx.cwd).root;
    const s = refresh(ctx).find(s => s.root === root);
    if (!s) { ctx.ui.notify('Unknown worktree', 'error'); return; }
    if (s.project && s.project !== 'off') {
      ctx.ui.notify('Project automation is configured. Use /verify-project status or /verify-project off.', 'info');
      return;
    }
    if (request[1] === 'off') {
      delete s.state.automaticApproval;
      persist(s);
      ctx.ui.notify('Automatic checks disabled.', 'info');
      return;
    }
    if (!ctx.hasUI || !ctx.isProjectTrusted() || s.issue ||
        s.state.approvedConfig !== approval(pi, root, s.config, sessionRoot)) {
      ctx.ui.notify('Review and approve current rules with /verify-trust first.', 'error');
      return;
    }
    const targets = plan(parseRules(JSON.parse(s.config)).rules)
      .filter(i => i.required).map(i => automaticTarget(i.check)).filter(Boolean);
    const key = automaticKey(s);
    if (!targets.length || !await ctx.ui.confirm('Run automatic verification outside Pi Bash permissions?',
        `Allow make targets ${targets.join(', ')} at task completion in ${root} on ${branch(root)}? This runs project code without Bash tool prompts. It can use Docker, downloads and local fixtures. Approval applies to this session and these checks only.`)) return;
    s.state.automaticApproval = key;
    persist(s);
    ctx.ui.notify('Automatic checks enabled. Use /verify-auto off to disable.', 'info');
  } });
  pi.registerCommand('verify-reset', { description: 'Invalidate receipts after user confirmation', handler: async (args, ctx) => {
    const s = refresh(ctx).find(s => s.root === (args.trim() ? realpathSync(args.trim()) : identity(ctx.cwd).root));
    if (!s) return;
    const count = Object.values(s.state.receipts).filter(r => r.state === 'passed').length;
    if (count && (!ctx.hasUI || !await ctx.ui.confirm('Reset verification?', `Invalidate ${count} passed receipt(s) in ${s.root}? Baseline and trust remain.`))) return;
    s.state.receipts = {}; save(s.root, session, s.state); refresh(ctx);
    ctx.ui.notify('Receipts cleared. Baseline and trust retained.', 'info');
  } });
  pi.registerCommand('verify-exception', { description: 'Record a user exception (never a verification pass)', handler: async (args, ctx) => {
    const [key, target] = args.trim().split(/\s+/, 2);
    const s = refresh(ctx).find(s => s.root === (target ? realpathSync(target) : identity(ctx.cwd).root));
    const item = s?.items.find(i => i.key === key || (i.check.type === 'skill' && i.check.name === key));
    if (!s || !item || !ctx.hasUI || !await ctx.ui.confirm('Record unverified exception?', `Mark ${item.check.type} ${item.key.slice(0,12)} in ${s.root} as SKIPPED? Required checks remain incomplete.`)) return;
    s.state.receipts[item.key] = {state:'skipped',fingerprint:item.fingerprint,configHash:s.configHash,worktree:s.root,common:s.state.baseline.common,checkKey:item.key,durationMs:0,reason:'User-confirmed exception; NOT verified',evidence:'user-exception',at:new Date().toISOString()};
    persist(s); refresh(ctx);
  } });
  pi.registerCommand('verify', { description: 'Request outstanding verification through permission-controlled tools', handler: (_args, ctx) => {
    const snapshots = refresh(ctx);
    if (fault || snapshots.some(s => s.issue)) { ctx.ui.notify(lastDetail, 'error'); return; }
    if (!snapshots.some(s => s.items.some(i => i.state !== 'passed'))) { ctx.ui.notify(lastDetail, 'info'); return; }
    pi.sendUserMessage('Run outstanding path verification with path_verification. For skills read supplied full instructions, inspect inputs and submit structured preflight evidence before runner; after runner submit postflight evidence and remaining gaps. Do not use live services. Report incomplete checks.', { expandPromptTemplates: false });
  } });

  function checkMissing(check: Check, skillText?: string) { return check.type === 'skill' && !skillText; }
  pi.registerTool({ name: 'path_verification', label: 'Path verification', description: 'Inspect rules and run checks; skill checks need agent-reported preflight and postflight evidence. Output suppresses raw command output.', parameters: Type.Object({ action: Type.Union([Type.Literal('status'),Type.Literal('preflight'),Type.Literal('run'),Type.Literal('postflight')]), worktree: Type.Optional(Type.String()), key: Type.Optional(Type.String()), evidence: Type.Optional(Type.Object({ reviewedFiles: Type.Array(Type.String()), findings: Type.Array(Type.String()), outcome: Type.Union([Type.Literal('passed'), Type.Literal('failed'), Type.Literal('blocked'), Type.Literal('incomplete')]), gaps: Type.Array(Type.String()), artifacts: Type.Array(Type.String()) })) }), executionMode: 'sequential', async execute(_id, params, signal, _update, ctx) {
    try {
      const snapshots = refresh(ctx);
      if (fault) throw new Error(fault);
      if (params.action === 'status') return { content: [{type:'text' as const,text:`${render(snapshots, true)}\nFull skill instructions for pending skills:\n${snapshots.flatMap(s=>s.items.filter(i=>i.check.type==='skill' && i.skillText).map(i=>`${i.check.type==='skill' ? i.check.name : ''}: ${i.skillText}`)).join('\n')}`}], details: {} };
      const s = snapshots.find(s => s.root === (params.worktree ?? identity(ctx.cwd).root));
      if (!s || s.issue) throw new Error(s?.issue ?? 'Unknown worktree');
      const item = s.items.find(i=>i.key === params.key || (i.check.type === 'skill' && i.check.name === params.key));
      if (!item) throw new Error('Unknown check key; call status first');
      if (s.project === 'on' && s.state.approvedConfig !== approval(pi, s.root, s.config, sessionRoot))
        throw new Error('Project automation cannot authorize manual tools or skills. Use /verify-trust for a session approval.');
      if (item.state === 'blocked' && (checkMissing(item.check, item.skillText) || !s.state.approvedConfig || (item.check.type === 'skill' && !item.check.runner))) throw new Error('Check blocked by trust, missing skill, or missing deterministic runner');
      if (item.state === 'passed' && params.action === 'run') return { content:[{type:'text' as const,text:'PASS cached for current fingerprint'}],details:{} };
      const check = item.check;
      const prior = s.state.receipts[item.key];
      if (params.action === 'preflight' || params.action === 'postflight') {
        if (check.type !== 'skill' || !item.skillText) throw new Error('Skill and instructions required');
        const e = params.evidence;
        if (!e || !e.reviewedFiles.length || (params.action === 'postflight' && (!e.findings.length || !e.artifacts.length))) throw new Error('Structured review and artifact references required');
        if (e.outcome !== 'passed') throw new Error('Review outcome must be passed; failed, blocked and incomplete judgments cannot pass');
        if (e.gaps.length) throw new Error('Review reports gaps; mark incomplete and resolve gaps first');
        if (params.action === 'preflight') {
          s.state.receipts[item.key] = { state:'blocked', fingerprint:item.fingerprint, configHash:s.configHash, skillHash:digest(item.skillText), worktree:s.root, common:s.state.baseline.common, checkKey:item.key, durationMs:0, reason:'Preflight agent-reported; runner pending', evidence:'agent-reported', at:new Date().toISOString() };
          // Keep evidence only as hashes, never reviewed source or descriptions in private receipts.
          (s.state.receipts[item.key] as Receipt & { preflightHash: string }).preflightHash = digest(JSON.stringify(e));
        } else {
          if (!prior || prior.reason !== 'Runner passed; postflight pending' || prior.fingerprint !== item.fingerprint || prior.skillHash !== digest(item.skillText)) throw new Error('Machine runner must pass on current inputs first');
          prior.state='passed'; prior.reason='Runner passed; agent-reported postflight, not independent skill verification'; prior.evidence='agent-reported';
          (prior as Receipt & { postflightHash: string }).postflightHash = digest(JSON.stringify(e));
        }
        persist(s); refresh(ctx);
        return {content:[{type:'text' as const,text:`${params.action} recorded as agent-reported judgment, not independently verified. ${params.action === 'preflight' ? 'Now run the deterministic runner.' : 'Skill PASS combines runner evidence and agent report.'}`}],details:{}};
      }
      if (params.action !== 'run') throw new Error('Unknown action');
      if (check.type === 'skill' && (!prior || prior.reason !== 'Preflight agent-reported; runner pending' || prior.fingerprint !== item.fingerprint || prior.skillHash !== digest(item.skillText!))) throw new Error('Current structured preflight required before runner');
      const command = check.type === 'skill' ? check.runner! : check;
      const cwd = resolve(s.root, command.cwd);
      if (!isAbsolute(cwd) || !existsSync(cwd) || (realpathSync(cwd) !== s.root && !realpathSync(cwd).startsWith(s.root + '/'))) throw new Error('Command cwd missing or outside worktree');
      const home = mkdtempSync(join(tmpdir(), 'pi-verify-'));
      const marker = randomBytes(16).toString('hex');
      const baseEnv = item.comparisonBase ? ` CHECK_BASE=${quote(item.comparisonBase)}` : '';
      const shell = `cd ${quote(cwd)} && { env -i PATH=${quote(process.env.PATH ?? '/usr/bin:/bin')} HOME=${quote(home)} CHECKPOINT_DISABLE=1 AWS_EC2_METADATA_DISABLED=true TF_INPUT=0${baseEnv} bash -c ${quote(command.command)}; pv_result=$?; printf '\\nPV_EXIT:${marker}:%s\\n' "$pv_result"; exit "$pv_result"; }`;
      const started = Date.now();
      const runId = `${s.root}:${item.key}`;
      running.add(runId);
      s.state.receipts[item.key] = { ...prior, comparisonBase: item.comparisonBase, sourceFingerprint: item.sourceFingerprint, skillFingerprint: item.skillFingerprint, commandRef: check.type === 'skill' ? `skill:${check.name}:runner` : `command:${item.key}`, commandHash: digest(command.command), cwd: command.cwd, timeoutSeconds: command.timeoutSeconds, timedOut: false, cancelled: false, state:'running', fingerprint:item.fingerprint, configHash:s.configHash, skillHash:check.type==='skill' ? digest(item.skillText!) : undefined, worktree:s.root, common:s.state.baseline.common, checkKey:item.key, durationMs:0, reason:'Command running', evidence:'machine', at:new Date().toISOString() };
      persist(s);
      const ready = refresh(ctx).find(next => next.root === s.root)?.items.find(next => next.key === item.key);
      if (fault || !ready || ready.fingerprint !== item.fingerprint || ready.state !== 'running') {
        running.delete(runId);
        removeRunnerHome(home);
        s.state.receipts[item.key] = { ...s.state.receipts[item.key], state:'blocked', reason:'Inputs or trust changed before runner started' };
        persist(s);
        throw new Error('Inputs or trust changed before runner started');
      }
      let response: Awaited<ReturnType<typeof ctx.executeTool>> | undefined;
      try { response = await ctx.executeTool('bash', { command: shell, timeout: command.timeoutSeconds }, { signal }); }
      catch { response = undefined; }
      finally { removeRunnerHome(home); running.delete(runId); }
      const durationMs = Date.now() - started;
      const raw = response?.result?.content?.filter(c=>c.type==='text').map(c=>c.text).join('\n') ?? '';
      const match = raw.match(new RegExp(`PV_EXIT:${marker}:(\\d+)`));
      const code = match ? Number(match[1]) : undefined;
      const still = refresh(ctx).find(next=>next.root===s.root)?.items.find(next=>next.key===item.key);
      let trustCurrent = false;
      try { trustCurrent = s.state.approvedConfig === approval(pi, s.root, config(s.root), sessionRoot); }
      catch { /* A missing skill or invalidated policy is stale, never a passed run. */ }
      const stale = !still || still.fingerprint !== item.fingerprint || !trustCurrent || checkMissing(check, still.skillText);
      const receipt = complete({isError: !response || !!response.isError, exitCode: code, aborted: !!signal?.aborted || raw === 'Command aborted', timedOut: raw === `Command timed out after ${command.timeoutSeconds} seconds`, changed: stale, durationMs, outputHash:digest(raw)}, { fingerprint:item.fingerprint, configHash:s.configHash, skillHash:check.type==='skill' ? digest(item.skillText!) : undefined, worktree:s.root, common:s.state.baseline.common, checkKey:item.key }, check.type === 'skill');
      Object.assign(receipt, { comparisonBase: item.comparisonBase, preflightHash: prior?.preflightHash, sourceFingerprint: item.sourceFingerprint, skillFingerprint: item.skillFingerprint, commandRef: check.type === 'skill' ? `skill:${check.name}:runner` : `command:${item.key}`, commandHash: digest(command.command), cwd: command.cwd, timeoutSeconds: command.timeoutSeconds, timedOut: raw === `Command timed out after ${command.timeoutSeconds} seconds`, cancelled: !!signal?.aborted || raw === 'Command aborted' });
      const { state, reason } = receipt;
      s.state.receipts[item.key] = receipt;
      persist(s); refresh(ctx);
      return {content:[{type:'text' as const,text:`${state.toUpperCase()} ${check.type} ${item.key.slice(0,12)} ${reason}; ${durationMs}ms. Raw output suppressed. Output SHA-256 ${receipt.outputHash}.`}],details:{ receipt },isError:state==='failed' || state==='stale'};
    } catch (error) { return {content:[{type:'text' as const,text:`BLOCK: ${(error as Error).message}`}],details:{},isError:true}; }
  } });
}
