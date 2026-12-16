import { createHash } from 'node:crypto';

export type Check =
  | { type: 'command'; command: string; cwd: string; timeoutSeconds: number; compareBase?: true }
  | { type: 'skill'; name: string; runner?: { command: string; cwd: string; timeoutSeconds: number }; dependencies: string[] };
export type Rule = { id: string; paths: string[]; exclude: string[]; inputs: string[]; required: boolean; checks: Check[] };
export type Rules = { version: 1; rules: Rule[] };
const object = (x: unknown): x is Record<string, unknown> => x !== null && typeof x === 'object' && !Array.isArray(x);
function fields(x: Record<string, unknown>, allowed: string[], required: string[], where: string) {
  for (const key of Object.keys(x)) if (!allowed.includes(key)) throw new Error(`${where}: unknown field ${key}`);
  for (const key of required) if (!(key in x)) throw new Error(`${where}: missing ${key}`);
}
function text(x: unknown, where: string): string {
  if (typeof x !== 'string' || !x.trim() || x.includes('\0')) throw new Error(`${where}: expected nonempty string`);
  return x;
}
function list(x: unknown, where: string, nonempty = false): string[] {
  if (!Array.isArray(x) || (nonempty && x.length === 0)) throw new Error(`${where}: expected ${nonempty ? 'nonempty ' : ''}array`);
  return x.map((v, i) => text(v, `${where}[${i}]`));
}
function relative(x: unknown, where: string) {
  const value = text(x, where);
  if (value.startsWith('/') || value.split('/').some(part => part === '..' || part === '.') || value.includes('\\')) throw new Error(`${where}: must be relative to repository`);
  return value;
}
function globs(x: unknown, where: string, nonempty = false) {
  return list(x, where, nonempty).map((s, i) => {
    relative(s, `${where}[${i}]`);
    if (/[{}\[\]!]/.test(s)) throw new Error(`${where}[${i}]: only *, ** and ? globs are supported`);
    return s;
  });
}
function runner(x: unknown, where: string) {
  if (!object(x)) throw new Error(`${where}: expected object`);
  fields(x, ['command', 'cwd', 'timeoutSeconds'], ['command', 'cwd', 'timeoutSeconds'], where);
  if (!Number.isInteger(x.timeoutSeconds) || (x.timeoutSeconds as number) < 1 || (x.timeoutSeconds as number) > 3600) throw new Error(`${where}: timeoutSeconds must be 1..3600`);
  return { command: text(x.command, `${where}.command`), cwd: x.cwd === '.' ? '.' : relative(x.cwd, `${where}.cwd`), timeoutSeconds: x.timeoutSeconds as number };
}
export function parseRules(value: unknown): Rules {
  if (!object(value)) throw new Error('rules: expected object');
  fields(value, ['version', 'rules'], ['version', 'rules'], 'rules');
  if (value.version !== 1 || !Array.isArray(value.rules)) throw new Error('rules: expected version 1 and rules array');
  const ids = new Set<string>();
  const rules = value.rules.map((entry, i): Rule => {
    const at = `rules[${i}]`;
    if (!object(entry)) throw new Error(`${at}: expected object`);
    fields(entry, ['id', 'paths', 'exclude', 'inputs', 'required', 'checks'], ['id', 'paths', 'checks', 'required'], at);
    const id = text(entry.id, `${at}.id`);
    if (!/^[a-z][a-z0-9-]*$/.test(id) || ids.has(id)) throw new Error(`${at}: invalid or duplicate id`);
    ids.add(id);
    if (typeof entry.required !== 'boolean' || !Array.isArray(entry.checks) || !entry.checks.length) throw new Error(`${at}: required must be boolean and checks nonempty`);
    const checks = entry.checks.map((check, j): Check => {
      const pos = `${at}.checks[${j}]`;
      if (!object(check)) throw new Error(`${pos}: expected object`);
      if (check.type === 'command') {
        fields(check, ['type', 'command', 'cwd', 'timeoutSeconds', 'compareBase'], ['type', 'command', 'cwd', 'timeoutSeconds'], pos);
        if ('compareBase' in check && check.compareBase !== true) throw new Error(`${pos}.compareBase: expected true`);
        return { type: 'command', ...runner({command:check.command,cwd:check.cwd,timeoutSeconds:check.timeoutSeconds}, pos),
          ...(check.compareBase ? { compareBase: true as const } : {}) };
      }
      if (check.type === 'skill') {
        fields(check, ['type', 'name', 'runner', 'dependencies'], ['type', 'name'], pos);
        const name = text(check.name, `${pos}.name`);
        if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(name)) throw new Error(`${pos}: invalid skill name`);
        return { type: 'skill', name, ...(check.runner === undefined ? {} : { runner: runner(check.runner, `${pos}.runner`) }), dependencies: globs(check.dependencies ?? [], `${pos}.dependencies`) };
      }
      throw new Error(`${pos}: unknown check type`);
    });
    return { id, paths: globs(entry.paths, `${at}.paths`, true), exclude: globs(entry.exclude ?? [], `${at}.exclude`), inputs: globs(entry.inputs ?? [], `${at}.inputs`), required: entry.required as boolean, checks };
  });
  return { version: 1, rules };
}
export function matches(pattern: string, path: string): boolean {
  const pieces: string[] = ['^'];
  for (let i = 0; i < pattern.length; i++) {
    const c = pattern[i];
    if (c === '*' && pattern[i + 1] === '*') {
      i++;
      if (pattern[i + 1] === '/') { i++; pieces.push('(?:.*/)?'); }
      else pieces.push('.*');
    } else if (c === '*') pieces.push('[^/]*');
    else if (c === '?') pieces.push('[^/]');
    else pieces.push(c.replace(/[|\\{}()[\]^$+?.]/g, '\\$&'));
  }
  return new RegExp(pieces.join('') + '$').test(path);
}
export function applicable(rules: Rules, changed: string[]): Rule[] {
  return rules.rules.filter(r => changed.some(path => r.paths.some(p => matches(p, path)) && !r.exclude.some(p => matches(p, path))));
}
export function checkKey(check: Check): string { return createHash('sha256').update(JSON.stringify(check)).digest('hex'); }
export function plan(rules: Rule[]): { check: Check; key: string; rules: string[]; required: boolean; inputs: string[] }[] {
  const checks = new Map<string, { check: Check; key: string; rules: string[]; required: boolean; inputs: string[] }>();
  for (const rule of rules) for (const check of rule.checks) {
    const key = checkKey(check);
    const existing = checks.get(key);
    if (existing) { existing.rules.push(rule.id); existing.required ||= rule.required; existing.inputs.push(...rule.paths, ...rule.inputs); }
    else checks.set(key, { check, key, rules: [rule.id], required: rule.required, inputs: [...rule.paths, ...rule.inputs] });
  }
  return [...checks.values()];
}
