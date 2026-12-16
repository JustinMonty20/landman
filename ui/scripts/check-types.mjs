import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, symlinkSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, relative, resolve } from 'node:path';
import { ESLint } from 'eslint';
import typescript from 'typescript';
import ts from 'typescript-eslint';

const rules = [
  'no-floating-promises', 'no-unsafe-assignment', 'no-unsafe-call',
  'no-unsafe-member-access', 'no-unsafe-return',
];

async function scan(cwd) {
  const files = ['src/**/*.ts', 'tests/**/*.ts'];
  // Use one static project for both revisions, without generated Svelte files.
  const config = JSON.parse(readFileSync('tsconfig.lint.json', 'utf8'));
  const { fileNames, options, errors } = typescript.parseJsonConfigFileContent(
    { ...config, include: files }, typescript.sys, cwd,
  );
  if (errors.length) throw new Error(errors.map(error => error.messageText).join('\n'));
  const program = typescript.createProgram(fileNames, options);
  const lint = new ESLint({
    cwd,
    overrideConfigFile: true,
    allowInlineConfig: false,
    overrideConfig: [{
      files,
      languageOptions: { parser: ts.parser, parserOptions: { programs: [program], tsconfigRootDir: cwd } },
      plugins: { '@typescript-eslint': ts.plugin },
      rules: Object.fromEntries(rules.map(name => ['@typescript-eslint/' + name, 'error'])),
    }],
  });
  const findings = [];
  for (const file of await lint.lintFiles(files)) {
    const name = relative(cwd, file.filePath);
    const lines = file.source?.split('\n');
    for (const message of file.messages) {
      if (message.fatal || !message.ruleId || !lines) throw new Error(name + ': ' + message.message);
      const key = JSON.stringify([name, message.ruleId, message.message, lines[message.line - 1].trim()]);
      findings.push({ key, location: name + ':' + message.line + ':' + message.column, message });
    }
  }
  return findings;
}

const base = process.env.CHECK_BASE || 'origin/main';
const commit = execFileSync('git', ['merge-base', '--', base, 'HEAD'], { encoding: 'utf8' }).trim();
const dir = mkdtempSync(join(tmpdir(), 'landman-types-'));
try {
  const archive = execFileSync('git', ['-C', '..', 'archive', commit + ':ui'], { maxBuffer: 32 * 1024 * 1024 });
  execFileSync('tar', ['-xf', '-', '-C', dir], { input: archive });
  symlinkSync(resolve('node_modules'), join(dir, 'node_modules'), 'dir');
  const baseline = new Map();
  for (const { key } of await scan(dir)) baseline.set(key, (baseline.get(key) ?? 0) + 1);
  const current = await scan(process.cwd());
  let added = 0;
  for (const { key, location, message } of current) {
    if (baseline.get(key)) {
      baseline.set(key, baseline.get(key) - 1);
    } else {
      console.error(location, message.ruleId, message.message);
      added++;
    }
  }
  console.log('Typed lint:', current.length, 'findings,', added, 'new');
  if (added) process.exitCode = 1;
} finally {
  rmSync(dir, { recursive: true, force: true });
}
