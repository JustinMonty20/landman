import test from 'node:test';
import assert from 'node:assert/strict';
import { spawn, spawnSync, execFileSync } from 'node:child_process';
import { accessSync, chmodSync, constants, mkdtempSync, mkdirSync, writeFileSync, readFileSync, rmSync, existsSync, readdirSync, symlinkSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
const extension = resolve('.pi/extensions/path-verification/index.ts');
const provider = resolve('test/fixtures/path-verification-provider.ts');
const git = (root, ...args) => execFileSync('git', ['-C', root, ...args], { encoding: 'utf8' }).trim();
const evidence = { reviewedFiles: ['src/checked.txt'], findings: ['Reviewed fixture'], outcome: 'passed', gaps: [], artifacts: ['fixture-log'] };
const fixture = (checks, required = true) => {
  const root = mkdtempSync(join(tmpdir(), 'pv-runner-'));
  git(root, 'init', '-q'); git(root, 'config', 'user.name', 'Fixture'); git(root, 'config', 'user.email', 'fixture@example.invalid');
  mkdirSync(join(root, '.pi'), { recursive: true }); mkdirSync(join(root, '.agents/skills/fixture'), { recursive: true }); mkdirSync(join(root, 'src'));
  writeFileSync(join(root, '.agents/skills/fixture/SKILL.md'), '---\nname: fixture\ndescription: Fixture skill for local tests.\n---\nReview inputs and report findings.\n');
  writeFileSync(join(root, 'src/checked.txt'), 'base');
  writeFileSync(join(root, '.pi/verification-rules.json'), JSON.stringify({version:1,rules:[{id:'fixture',paths:['src/**'],required,checks}]}));
  git(root, 'add', '.'); git(root, 'commit', '-qm', 'fixture base');
  return root;
};
const command = (shell, timeoutSeconds = 2) => ({type:'command',command:shell,cwd:'.',timeoutSeconds});
const skill = (shell) => ({type:'skill',name:'fixture',runner:{command:shell,cwd:'.',timeoutSeconds:2},dependencies:['.agents/skills/fixture/**']});
const state = root => {
  const dir = git(root,'rev-parse','--path-format=absolute','--git-dir') + '/pi-path-verification';
  const files = existsSync(dir) ? readdirSync(dir).filter(f=>f.endsWith('.json')) : [];
  return files.length ? JSON.parse(readFileSync(join(dir, files[0]), 'utf8')) : null;
};
class Rpc {
  constructor(root, env = {}, saved = false) {
    this.child = spawn('pi',['--mode','rpc','--offline','--approve',...(saved ? ['--session',join(root,'.git/fixture-session.jsonl')] : ['--no-session']),'--no-context-files','--no-mcp','--no-extensions','-e',extension,'-e',provider,'--model','path-fixture/local'],{cwd:root, env:{...process.env,...env},stdio:['pipe','pipe','pipe']});
    this.rows=[]; this.waiters=[]; this.stderr=''; this.buffer=''; this.sequence=0; this.confirm=true;
    this.child.stderr.on('data', data => {this.stderr += data;});
    this.child.stdout.on('data', data => { this.buffer += data; let i;
      while ((i = this.buffer.indexOf('\n')) !== -1) {
        const row = JSON.parse(this.buffer.slice(0,i)); this.buffer=this.buffer.slice(i+1);
        this.rows.push(row);
        if(row.type==='extension_ui_request' && row.method==='confirm') this.child.stdin.write(JSON.stringify({type:'extension_ui_response',id:row.id,confirmed:this.confirm})+'\n');
        for(const w of [...this.waiters]) if(w.match(row)){this.waiters.splice(this.waiters.indexOf(w),1);w.resolve(row);}
      }
    });
  }
  wait(match, ms = 20000) {
    const existing = this.rows.find(match); if(existing) return Promise.resolve(existing);
    return new Promise((resolve,reject)=>{const w={match,resolve};this.waiters.push(w); const timer=setTimeout(()=>{this.waiters.splice(this.waiters.indexOf(w),1); reject(new Error(`RPC deadline: ${this.stderr}; ${JSON.stringify(this.rows.slice(-4))}`));},ms); w.resolve=row=>{clearTimeout(timer);resolve(row);};});
  }
  async send(type, fields = {}) {
    const id = `request-${++this.sequence}`;
    const result = this.wait(row=>row.type==='response' && row.id===id);
    this.child.stdin.write(JSON.stringify({id,type,...fields})+'\n');
    const row=await result; assert.equal(row.success,true,JSON.stringify(row)); return row;
  }
  async prompt(message) {
    const before=this.rows.filter(r=>r.type==='agent_settled').length;
    const result=await this.send('prompt',{message});
    if(result.data.disposition==='started') await this.wait((r)=>r.type==='agent_settled' && this.rows.filter(x=>x.type==='agent_settled').length>before,30000);
    return result;
  }
  async steps(steps){ const start=this.rows.length; await this.prompt('FIXTURE '+JSON.stringify(steps)); return this.rows.slice(start).filter(r=>r.type==='tool_execution_end' && r.toolName==='path_verification'); }
  async close(){this.child.stdin.end(); await new Promise((resolve,reject)=>{const timer=setTimeout(()=>{this.child.kill('SIGTERM');reject(new Error(`Pi did not exit: ${this.stderr}; ${JSON.stringify(this.rows.slice(-5))}`));},3000);this.child.once('exit',code=>{clearTimeout(timer); code===0?resolve():reject(new Error(`Pi exit ${code}: ${this.stderr}`));});});}
}
async function withRpc(checks, run, options={}) {
  const root=fixture(checks,options.required);
  const rpc=new Rpc(root,options.env);
  try { await rpc.prompt('/verify-status'); writeFileSync(join(root,'src/checked.txt'),'changed'); await rpc.prompt('/verify-trust'); await run({root,rpc,receipts:()=>Object.values(state(root).receipts)}); }
  finally { try {await rpc.close();} finally {rmSync(root,{force:true,recursive:true});} }
}
test('registered runner uses nested permission-aware bash, retains exit, reuses receipt and suppresses output',async()=>{
  await withRpc([command('printf secret-credential; exit 0')],async({rpc,receipts,root})=>{
    const key=keyFor(root);
    const start=rpc.rows.length;
    await rpc.prompt('/verify-status');
    assert(rpc.rows.slice(start).some(r=>r.method==='notify' && r.message?.includes(key)));
    const results=await rpc.steps([{action:'run',key},{action:'run',key}]);
    assert.match(JSON.stringify(results.at(-1).result), /PASS cached/);
    assert.equal(receipts()[0]?.state,'passed');
    assert.equal(receipts()[0]?.exitCode,0);
    assert(!JSON.stringify(receipts()).includes('secret-credential'));
    assert(!JSON.stringify(results).includes('secret-credential'));
    assert(rpc.rows.some(r=>r.type==='tool_execution_end' && r.toolName==='bash' && r.parentToolCallId));
  });
});
test('Pi pins the comparison commit and invalidates receipts when the PR parent changes', async () => {
  const root = fixture([{ ...command('printf %s "$CHECK_BASE" > .git/observed'), compareBase: true }]);
  const initial = git(root, 'rev-parse', 'HEAD');
  git(root, 'branch', 'parent');
  git(root, 'commit', '--allow-empty', '-qm', 'parent work');
  const parent = git(root, 'rev-parse', 'HEAD');
  git(root, 'commit', '--allow-empty', '-qm', 'child work');
  const rpc = new Rpc(root, { CHECK_BASE: 'parent' });
  try {
    await rpc.prompt('/verify-status');
    writeFileSync(join(root, 'src/checked.txt'), 'changed');
    await rpc.prompt('/verify-trust');
    const key = keyFor(root);
    const observed = () => readFileSync(join(root, '.git/observed'), 'utf8');
    await rpc.steps([{ action: 'run', key }]);
    assert.equal(observed(), initial);
    const original = state(root).receipts[key];
    git(root, 'branch', '-f', 'parent', parent);
    await rpc.steps([{ action: 'run', key }]);
    assert.equal(observed(), parent);
    const current = state(root).receipts[key];
    assert.equal(current.state, 'passed');
    assert.equal(current.comparisonBase, parent);
    assert.notEqual(current.fingerprint, original.fingerprint);
  } finally {
    await rpc.close();
    rmSync(root, { recursive: true, force: true });
  }
});

function keyFor(root){const text=readFileSync(join(root,'.pi/verification-rules.json'),'utf8');const check=JSON.parse(text).rules[0].checks[0];return awaitKey(check.type==='skill' && !check.dependencies ? {...check,dependencies:[]} : check);}
const awaitKey=check=>createHash('sha256').update(JSON.stringify(check)).digest('hex');
test('exit status, timeout, cancellation and permission denial remain incomplete', async t=>{
  for (const [name,shell,opts,reason] of [
    ['exit','exit 7',{},'Exit 7'],
    ['timeout','sleep 5',{timeout:1},'Timed out'],
    ['denied','echo never-runs',{env:{PV_FIXTURE_BLOCK_BASH:'1'}},'No exit marker'],
    ['cancel','sleep 20 & echo $! > .git/pv-child; wait',{},'Cancelled'],
  ]) await t.test(name,async()=>{
    await withRpc([command(shell,opts.timeout ?? 30)],async({rpc,root,receipts})=>{
      const key=keyFor(root);
      let aborted;
      if(name==='cancel') {
        const started=rpc.wait(r=>r.type==='tool_execution_start' && r.toolName==='bash');
        aborted=started.then(()=>new Promise(resolve=>setTimeout(resolve,100))).then(()=>rpc.send('abort'));
      }
      const results=await rpc.steps([{action:'run',key}]);
      await aborted;
      assert.equal(receipts()[0].state,'failed',JSON.stringify(results));
      assert.match(receipts()[0].reason, new RegExp(reason));
      if(name==='exit') assert.equal(receipts()[0].exitCode,7);
if(name==='denied') assert.equal(receipts()[0].exitCode,null);
if(name==='timeout') assert.equal(receipts()[0].timedOut,true);
if(name==='cancel') assert.equal(receipts()[0].cancelled,true);
      if(name==='denied') assert(!rpc.rows.some(r=>r.type==='tool_execution_end' && r.toolName==='bash' && !r.isError));
      if(name==='cancel') {
        const pid=Number(readFileSync(join(root,'.git/pv-child'),'utf8'));
        await new Promise(resolve=>setTimeout(resolve,100));
        const status=spawnSync('ps',['-o','stat=','-p',String(pid)],{encoding:'utf8'}).stdout.trim();
        assert(!status || status.startsWith('Z'),`child survived cancellation: ${status}`);
      }
    },opts);
  });
});
test('timeout stops a spawned child process',async()=>{
  await withRpc([command('sleep 20 & echo $! > .git/pv-child; wait',1)],async({rpc,root,receipts})=>{
    await rpc.steps([{action:'run',key:keyFor(root)}]);
    assert.equal(receipts()[0].reason,'Timed out');
    const pid=Number(readFileSync(join(root,'.git/pv-child'),'utf8'));
    await new Promise(resolve=>setTimeout(resolve,150));
    const status=spawnSync('ps',['-o','stat=','-p',String(pid)],{encoding:'utf8'}).stdout.trim();
    assert(!status || status.startsWith('Z'),`child survived timeout: ${status}`);
  });
});
test('source changes during nested execution stale its receipt',async()=>{
  await withRpc([command('sleep 0.5; printf done')],async({rpc,root,receipts})=>{
    const started=rpc.wait(r=>r.type==='tool_execution_start' && r.toolName==='bash').then(()=>new Promise(resolve=>setTimeout(resolve,100))).then(()=>writeFileSync(join(root,'src/checked.txt'),'mid-run'));
    await rpc.steps([{action:'run',key:keyFor(root)}]); await started;
    assert.equal(receipts()[0].state,'stale');
  });
});
test('skill requires successful structured preflight and postflight after runner',async()=>{
  await withRpc([skill('printf fixture-runner')],async({rpc,root,receipts})=>{
    const key=keyFor(root);
    let results=await rpc.steps([{action:'run',key},{action:'postflight',key,evidence},{action:'preflight',key,evidence:{...evidence,gaps:['unsupported input']}},{action:'preflight',key,evidence:{...evidence,outcome:'FAILED'}},{action:'preflight',key,evidence}]);
    assert.match(JSON.stringify(results[0].result),/preflight required/);
    assert.match(JSON.stringify(results[1].result),/Machine runner must pass/);
    assert.match(JSON.stringify(results[2].result),/Review reports gaps/);
    assert.equal(receipts()[0]?.state,'blocked');
    assert.equal(receipts()[0].reason,'Preflight agent-reported; runner pending');
    results=await rpc.steps([{action:'run',key},{action:'postflight',key,evidence:{...evidence,outcome:'failed'}},{action:'postflight',key,evidence}]);
    assert.match(JSON.stringify(results[1].result),/outcome must be passed/);
    assert.equal(receipts()[0].state,'passed');
    assert.equal(receipts()[0].evidence,'agent-reported');
    assert(!JSON.stringify(receipts()).includes('fixture-runner'));
  });
});
test('advisory failure does not gate completion; reset requires confirmation and clears receipts',async()=>{
  await withRpc([command('exit 9')],async({rpc,root,receipts})=>{
    await rpc.steps([{action:'run',key:keyFor(root)}]);
    assert.equal(receipts()[0].state,'failed');
    assert(rpc.rows.some(r=>r.type==='agent_settled'));
    assert(rpc.rows.some(r=>r.method==='setStatus' && r.statusText?.includes('PASS')));
  },{required:false});
  await withRpc([command('true')],async({rpc,root,receipts})=>{
    await rpc.steps([{action:'run',key:keyFor(root)}]); assert.equal(receipts()[0].state,'passed');
    rpc.confirm=false;
    await rpc.prompt('/verify-reset'); assert.equal(receipts()[0].state,'passed');
    rpc.confirm=true;
    await rpc.prompt('/verify-reset'); assert.deepEqual(receipts(),[]);
    const notices=rpc.rows.filter(r=>r.method==='confirm' && r.title==='Reset verification?');
    assert.equal(notices.length,2);
  });
});
function managedFixture() {
  const root = fixture([command('make check-standards', 10), command('make check-ui'), command('touch unsafe')]);
  writeFileSync(join(root,'.gitignore'),'.worktrees/\n');
  mkdirSync(join(root,'scripts/verification'), {recursive:true});
  mkdirSync(join(root,'.pi/extensions/path-verification'), {recursive:true});
  for (const file of ['scripts/verification/project.mjs','scripts/verification/paths.mjs','scripts/verification/local_checks.py',
    '.pi/extensions/path-verification/changes.ts','.pi/extensions/path-verification/rules.ts']) {
    writeFileSync(join(root,file),readFileSync(file));
  }
  const bin = join(root,'.git/home/.local/bin');
  mkdirSync(bin,{recursive:true});
  const fake = (name, body) => writeFileSync(join(bin,name),'#!/bin/sh\nset -eu\n' + body + '\n',{mode:0o755});
  for (const name of ['actionlint','errcheck','golangci-lint','gosec','govulncheck','goose','shellcheck','zizmor']) fake(name,'exit 17');
  fake('systemctl',`dir=$(git rev-parse --absolute-git-dir)
echo "$*" >> "$dir/systemctl-calls"
case "$2" in
  restart) rm -f "$dir/stopped";;
  is-active) test ! -e "$dir/stopped";;
esac`);
  fake('npm',`dir=$(git rev-parse --absolute-git-dir)
echo ready >> "$dir/setup-count"
mkdir -p node_modules/.bin
printf '#!/bin/sh\\nexit 0\\n' > node_modules/.bin/playwright
chmod +x node_modules/.bin/playwright`);
  mkdirSync(join(root,'ui'));
  writeFileSync(join(root,'ui/.gitignore'),'node_modules/\n');
  writeFileSync(join(root,'scripts/verification/setup.sh'),readFileSync('scripts/verification/setup.sh'));
  writeFileSync(join(root,'Makefile'), 'check-ui:\n\t@true\ncheck-ui-fast: check-types\n\t@true\ncheck-types:\n\t@grep -q fixed src/checked.txt\ncheck-standards:\n\t@echo full >> "$$(git rev-parse --absolute-git-dir)/full"\ncheck-standards-watch:\n\t@grep -q fixed src/checked.txt && exit 0; echo "src/checked.txt:12:2: private-data"; exit 1\n');
  git(root,'add','.');
  git(root,'commit','-qm','verification program');
  git(root,'branch','origin/main');
  return root;
}

function managedRpc(root) {
  const home = join(root,'.git/home');
  return new Rpc(root, { HOME:home, PATH:join(home,'.local/bin')+':'+process.env.PATH,
    XDG_CONFIG_HOME:join(home,'config'), GIT_CONFIG_GLOBAL:'/dev/null' });
}

test('persistent approval covers current and new task worktrees, not existing or outside siblings', async () => {
  const root = managedFixture();
  const other = join(root,'.worktrees','existing');
  const task = join(root,'.worktrees','task');
  const outside = join(root,'outside');
  const count = cwd => join(git(cwd,'rev-parse','--absolute-git-dir'),'setup-count');
  git(root,'worktree','add','-qb','existing',other);
  let rpc = managedRpc(root);
  try {
    rpc.confirm = false;
    await rpc.prompt('/verify-trust --project');
    assert(!existsSync(count(root)));
    rpc.confirm = true;
    await rpc.prompt('/verify-trust --project');
    assert(existsSync(count(root)), JSON.stringify(rpc.rows.slice(-6)));
    assert(!existsSync(count(other)));
    assert.match(readFileSync(join(root,'.git/systemctl-calls'),'utf8'), /--user enable --now/);
    const units = join(root,'.git/home/config/systemd/user');
    assert.match(readFileSync(join(units,readdirSync(units)[0]),'utf8'), /landman-guard.mjs.*--managed-watch/);
    await rpc.close();
    const moved = join(root,'.worktrees','moved');
    git(root,'worktree','move',other,moved);
    git(root,'worktree','add','-qb','task',task);
    git(root,'worktree','add','-qb','outside',outside);
    rpc = managedRpc(root);
    await rpc.prompt('/verify-project status');
    assert.equal(readFileSync(count(root),'utf8'),'ready\n');
    if (!existsSync(count(task))) {
      const errors = join(git(task,'rev-parse','--absolute-git-dir'),'setup-errors');
      assert.fail(existsSync(errors) ? readFileSync(errors,'utf8') : JSON.stringify(rpc.rows.slice(-5)));
    }
    assert.equal(readFileSync(count(task),'utf8'),'ready\n');
    assert(!existsSync(count(moved)));
    assert(!existsSync(count(outside)));
    writeFileSync(join(task,'src/checked.txt'),'ordinary change');
    await rpc.steps([]);
    const full = join(git(task,'rev-parse','--absolute-git-dir'),'full');
    assert.equal(readFileSync(full,'utf8'),'full\n');
    assert(!existsSync(join(task,'unsafe')));
    const hook = join(git(task,'rev-parse','--absolute-git-dir'),'landman-local-checks-hooks/pre-commit');
    assert.equal(spawnSync(hook,[],{cwd:task}).status,0);
    writeFileSync(join(task,'Makefile'),'check-standards:\n\t@touch unsafe\n');
    assert.notEqual(spawnSync(hook,[],{cwd:task}).status,0);
    await rpc.steps([]);
    assert(!existsSync(join(task,'unsafe')));
    assert(rpc.rows.some(r=>r.entry?.content?.includes('Project verification code changed')));
    await rpc.prompt('/verify-project off');
    assert(!existsSync(join(root,'.git/landman-verification.json')));
  } finally {
    await rpc.close();
    rmSync(root,{recursive:true,force:true});
  }
});

test('a new task with different setup code cannot inherit project approval', async () => {
  const root = managedFixture();
  const task = join(root,'.worktrees','different');
  const rpc = managedRpc(root);
  try {
    await rpc.prompt('/verify-trust --project');
    git(root,'worktree','add','-qb','different',task);
    writeFileSync(join(task,'scripts/verification/setup.sh'),'touch unsafe');
    await rpc.steps([{action:'status'}]);
    assert(!existsSync(join(task,'unsafe')));
    assert(!existsSync(join(git(task,'rev-parse','--absolute-git-dir'),'landman-ready.json')));
    assert(rpc.rows.some(r=>r.entry?.content?.includes('Project verification code changed')));
  } finally {
    await rpc.close();
    rmSync(root,{recursive:true,force:true});
  }
});

test('the managed watcher sends current, bounded diagnostics to Pi without raw command output', async () => {
  const root = managedFixture();
  const rpc = managedRpc(root);
  let watcher;
  try {
    await rpc.prompt('/verify-trust --project');
    watcher = spawn(process.execPath, ['.git/landman-guard.mjs','--managed-watch'], {cwd: root});
    let errors = '';
    watcher.stderr.on('data', chunk => {errors += chunk;});
    const report = join(root,'.git/landman-fast.json');
    for (let i=0;i<200 && !existsSync(report);i++) await new Promise(resolve=>setTimeout(resolve,20));
    assert(existsSync(report),errors);
    const data = JSON.parse(readFileSync(report,'utf8'));
    assert.equal(data.ok,false);
    assert(data.targets.includes('check-ui-fast'), 'failed prerequisite must fail its requested target');
    assert(!JSON.stringify(data).includes('private-data'));
    await rpc.steps([{fixtureWrite:'agent edit'}]);
    assert.equal(readFileSync(join(root,'src/checked.txt'),'utf8'),'agent edit');
    const notes = rpc.rows.filter(r=>r.entry?.content?.includes('Fast checks failed in'));
    assert.equal(notes.length,1,JSON.stringify(rpc.rows.slice(-6)));
    assert(notes[0].entry.content.includes('src/checked.txt:12:2'));
    assert(!notes[0].entry.content.includes('private-data'));
    await rpc.steps([{action:'status'}]);
    assert.equal(rpc.rows.filter(r=>r.entry?.content?.includes('Fast checks failed in')).length,1);
    writeFileSync(join(root,'notes.md'),'not a source change');
    await rpc.steps([{action:'status'}]);
    assert.equal(rpc.rows.filter(r=>r.entry?.content?.includes('Fast checks failed in')).length,2);
    await rpc.steps([{fixtureWrite:'fixed'}]);
    assert.equal(JSON.parse(readFileSync(report,'utf8')).ok,true);
    await rpc.prompt('/verify-project off');
    const denied = spawnSync(process.execPath, ['.git/landman-guard.mjs','--check'], {cwd:root});
    assert.notEqual(denied.status,0);
  } finally {
    watcher?.kill();
    await rpc.close();
    rmSync(root,{recursive:true,force:true});
  }
});

test('managed status detects disconnected hooks and stopped services; retry repairs both', async () => {
  const root = managedFixture();
  const rpc = managedRpc(root);
  try {
    await rpc.prompt('/verify-trust --project');
    assert(existsSync(join(root,'.git/landman-ready.json')));
    git(root,'config','--worktree','--unset','core.hooksPath');
    writeFileSync(join(root,'.git/stopped'),'');
    await rpc.prompt('/verify-project status');
    assert(rpc.rows.some(r=>r.message?.includes(root + ': repair')));
    await rpc.prompt('/verify-project retry');
    assert.equal(git(root,'config','--get','core.hooksPath'),join(root,'.git/landman-local-checks-hooks'));
    assert(!existsSync(join(root,'.git/stopped')));
    const hook = join(root,'.git/landman-local-checks-hooks/pre-commit');
    chmodSync(hook,0o644);
    await rpc.prompt('/verify-project retry');
    accessSync(hook, constants.X_OK);
    rmSync(hook);
    await rpc.prompt('/verify-project retry');
    accessSync(hook, constants.X_OK);
    writeFileSync(join(root,'.git/stopped'),'');
    const start = rpc.rows.length;
    await rpc.prompt('/verify-project status');
    assert(rpc.rows.slice(start).some(r=>r.message?.includes(root + ': repair')));
    const edited = readFileSync(hook,'utf8').replaceAll('\n','\r\n');
    writeFileSync(hook,edited);
    chmodSync(hook,0o644);
    await rpc.prompt('/verify-project retry');
    assert.equal(readFileSync(hook,'utf8'),edited);
    assert.throws(() => accessSync(hook, constants.X_OK));
    writeFileSync(join(root,'scripts/verification/setup.sh'),'touch unsafe');
    const result = spawnSync(process.execPath,['.git/landman-guard.mjs','--setup'],{cwd:root});
    assert.notEqual(result.status,0);
    assert(!existsSync(join(root,'unsafe')));
  } finally {
    await rpc.close();
    rmSync(root,{recursive:true,force:true});
  }
});

test('automatic completion needs separate approval and runs only pending Make checks', async () => {
  await withRpc([command('make check-standards'), command('touch unsafe')], async ({rpc, root, receipts}) => {
    const makefile = join(root, 'Makefile');
    const log = join(root, '.git', 'runs');
    writeFileSync(makefile, 'check-standards:\n\t@test -z "$$PRIVATE_TEST" && echo ran >> .git/runs\n\t@mkdir -p "$$HOME/go/pkg/mod/example" && touch "$$HOME/go/pkg/mod/example/file" && chmod 0555 "$$HOME/go/pkg/mod/example"\n\t@echo private-output\n');
    await rpc.steps([]);
    assert(!existsSync(log));
    rpc.confirm = false;
    await rpc.prompt('/verify-auto on');
    await rpc.steps([]);
    assert(!existsSync(log));
    rpc.confirm = true;
    await rpc.prompt('/verify-auto on');
    await rpc.steps([]);
    assert.equal(readFileSync(log, 'utf8'), 'ran\n');
    assert.equal(receipts()[0].state, 'passed');
    assert.equal(receipts()[0].automatic, true);
    assert(!existsSync(join(root, 'unsafe')));
    assert(!JSON.stringify(receipts()).includes('private-output'));
    await rpc.steps([]);
    assert.equal(readFileSync(log, 'utf8'), 'ran\n');
    writeFileSync(join(root, 'src/checked.txt'), 'changed again');
    await rpc.steps([]);
    assert.equal(readFileSync(log, 'utf8'), 'ran\nran\n');
    await rpc.prompt('/verify-auto off');
    writeFileSync(join(root, 'src/checked.txt'), 'stopped');
    await rpc.steps([]);
    assert.equal(readFileSync(log, 'utf8'), 'ran\nran\n');
  }, {env: {PRIVATE_TEST:'not for runner'}});
});

test('automatic completion never retries a denied tool or runs skills', async () => {
  await withRpc([command('make check-go'), skill('touch unsafe')], async ({rpc, root, receipts}) => {
    writeFileSync(join(root, 'Makefile'), 'check-go:\n\t@touch unsafe\n');
    await rpc.prompt('/verify-auto on');
    await rpc.steps([{action:'run', key:keyFor(root)}]);
    assert.equal(receipts()[0].state,'failed');
    assert(!existsSync(join(root, 'unsafe')));
  }, {env:{PV_FIXTURE_BLOCK_BASH:'1'}});
});

test('automatic execution stops after Makefile changes and does not accept arbitrary commands', async () => {
  await withRpc([command('make check-go'), command('make check-go; touch unsafe')], async ({rpc, root}) => {
    const makefile = join(root, 'Makefile');
    writeFileSync(makefile, 'check-go:\n\t@true\n');
    await rpc.prompt('/verify-auto on');
    writeFileSync(makefile, 'check-go:\n\t@touch unsafe\n');
    await rpc.steps([]);
    assert(!existsSync(join(root, 'unsafe')));
  });
});

test('operator abort stops an automatic check and cannot leave a pass', async () => {
  await withRpc([command('make check-go', 12)], async ({rpc, root, receipts}) => {
    writeFileSync(join(root, 'Makefile'), 'check-go:\n\t@sleep 6 & echo $$! > .git/child; wait; touch .git/finished\n');
    await rpc.prompt('/verify-auto on');
    const run = rpc.steps([]);
    const pidFile = join(root, '.git', 'child');
    for (let i = 0; i < 200 && !existsSync(pidFile); i++) await new Promise(resolve => setTimeout(resolve, 20));
    assert(existsSync(pidFile));
    await rpc.send('abort');
    await run;
    assert.equal(receipts()[0].state, 'failed');
    assert.equal(receipts()[0].cancelled, true);
    assert(!existsSync(join(root, '.git', 'finished')));
    const pid = readFileSync(pidFile, 'utf8').trim();
    const status = spawnSync('ps', ['-o', 'stat=', '-p', pid], { encoding: 'utf8' }).stdout.trim();
    assert(!status || status.startsWith('Z'), 'automatic recipe survived cancellation');
  });
});

test('automatic completion uses only the approved Makefile', async () => {
  await withRpc([command('make check-go')], async ({rpc, root, receipts}) => {
    writeFileSync(join(root, 'Makefile'), 'check-go:\n\t@touch .git/checked\n');
    await rpc.prompt('/verify-auto on');
    for (const name of ['GNUmakefile','makefile']) {
      writeFileSync(join(root, name), 'check-go:\n\t@touch .git/shadow\n');
    }
    await rpc.steps([]);
    assert(!existsSync(join(root,'.git/shadow')));
    assert(existsSync(join(root,'.git/checked')));
    assert.equal(receipts()[0].state, 'passed');
  });
});

test('automatic completion applies the deadline and does not repeat the timeout', async () => {
  await withRpc([command('make check-ui', 1)], async ({rpc, root, receipts}) => {
    writeFileSync(join(root, 'Makefile'), 'check-ui:\n\t@echo ran >> .git/runs; sleep 20\n');
    await rpc.prompt('/verify-auto on');
    await rpc.steps([]);
    assert.equal(receipts()[0].state, 'failed');
    assert.equal(receipts()[0].timedOut, true);
    assert.equal(readFileSync(join(root,'.git','runs'),'utf8'), 'ran\n');
  });
});

test('automatic failures stay failed without repeated execution', async () => {
  await withRpc([command('make check-lint')], async ({rpc, root, receipts}) => {
    const log = join(root, '.git', 'runs');
    writeFileSync(join(root, 'Makefile'), 'check-lint:\n\t@echo ran >> .git/runs\n\t@exit 1\n');
    await rpc.prompt('/verify-auto on');
    await rpc.steps([]);
    assert.equal(receipts()[0].state,'failed');
    assert.equal(receipts()[0].exitCode,2);
    assert.equal(readFileSync(log,'utf8'),'ran\n');
  });
});

test('missing approval reports a compact block without another model turn',async()=>{
  const root=fixture([command('touch .git/should-not-run')]);
  const rpc=new Rpc(root);
  try {
    await rpc.prompt('/verify-status');
    writeFileSync(join(root,'src/checked.txt'),'changed');
    const start=rpc.rows.length;
    await rpc.steps([{action:'status'}]);
    const rows=rpc.rows.slice(start);
    const entries=rows.filter(r=>r.type==='entry_appended' && r.entry?.customType==='path-verification');
    assert(!entries.some(r=>r.entry.content.startsWith('Verification incomplete. Attempt')));
    assert(entries.some(r=>r.entry.content.startsWith('BLOCK:')));
    assert(!entries.some(r=>r.entry.content.includes('Changes:')));
    assert.equal(existsSync(join(root,'.git/should-not-run')),false);
    assert.equal(Object.keys(state(root).receipts).length,0);
  } finally {await rpc.close();rmSync(root,{recursive:true,force:true});}
});

test('session fault reports a block without another model turn',async()=>{
  const root=fixture([command('touch .git/should-not-run')]);
  const rpc=new Rpc(root);
  try {
    await rpc.prompt('/verify-status');
    writeFileSync(join(root,'.pi/verification-rules.json'),'{not-json');
    const start=rpc.rows.length;
    await rpc.steps([{action:'status'}]);
    const rows=rpc.rows.slice(start);
    const entries=rows.filter(r=>r.type==='entry_appended' && r.entry?.customType==='path-verification');
    assert(!entries.some(r=>r.entry.content.startsWith('Verification incomplete. Attempt')));
    assert(entries.some(r=>r.entry.content.startsWith('BLOCK:')));
    assert.equal(existsSync(join(root,'.git/should-not-run')),false);
  } finally {await rpc.close();rmSync(root,{recursive:true,force:true});}
});

test('settlement bounds retries and states incomplete for required failures',async()=>{
  await withRpc([command('exit 4')],async({rpc,root})=>{
    const start=rpc.rows.length;
    await rpc.steps([{action:'run',key:keyFor(root)}]);
    const entries=rpc.rows.slice(start).filter(r=>r.type==='entry_appended' && r.entry?.customType==='path-verification');
    assert.equal(entries.filter(r=>r.entry.content.includes('no further automatic retry')).length,1);
    assert.equal(entries.filter(r=>r.entry.content.startsWith('Verification incomplete. Attempt')).length,1);
    assert.equal(rpc.rows.slice(start).filter(r=>r.type==='agent_settled').length,1);
  });
});
test('new worktree policy weakening blocks, and secondary trust targets selected worktree',async()=>{
  const root=fixture([command('true')]); const rpc=new Rpc(root); const other=join(root,'other');
  try {
    await rpc.prompt('/verify-status');
    git(root,'worktree','add','-qb','other',other);
    writeFileSync(join(other,'src/checked.txt'),'changed elsewhere');
    const original=readFileSync(join(other,'.pi/verification-rules.json'),'utf8');
    writeFileSync(join(other,'.pi/verification-rules.json'),JSON.stringify({version:1,rules:[]}));
    const discovered=rpc.rows.length;
    await rpc.prompt('/verify-status');
    assert(rpc.rows.slice(discovered).some(r=>r.method==='notify' && r.message?.includes('not explicitly trusted')));
    assert(rpc.rows.slice(discovered).some(r=>r.method==='setStatus' && r.statusText?.includes('BLOCK')));
    writeFileSync(join(other,'.pi/verification-rules.json'),original);
    await rpc.prompt('/verify-trust '+other);
    const trusted=await rpc.prompt('/verify-status');
    assert(trusted.data.disposition==='handled');
    assert(rpc.rows.some(r=>r.method==='notify' && r.message?.includes('REQUIRED PENDING')));
    await rpc.steps([{action:'run',key:keyFor(other),worktree:other}]);
    assert.equal(Object.values(state(other).receipts)[0]?.state,'passed');
    assert.deepEqual(state(root).receipts,{});
    writeFileSync(join(other,'.pi/verification-rules.json'),JSON.stringify({version:1,rules:[]}));
    const index=rpc.rows.length;
    await rpc.prompt('/verify-status');
    assert(rpc.rows.slice(index).some(r=>r.method==='setStatus' && r.statusText?.includes('BLOCK')));
    assert(rpc.rows.slice(index).some(r=>r.method==='notify' && r.message?.includes('not explicitly trusted')));
    const start=rpc.rows.length;
    await rpc.prompt('FIXTURE []');
    assert(rpc.rows.slice(start).some(r=>r.type==='message_end' && r.message?.customType==='path-verification' && r.message.content.includes('Verification incomplete')));
  } finally {await rpc.close(); rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});}
});
test('preexisting policy-free secondary worktree ignores unrelated edits but blocks relevant edits',async()=>{
const root=fixture([command('true')]); const other=join(root,'other');
git(root,'worktree','add','-qb','other',other);
git(other,'rm','-q','.pi/verification-rules.json');
git(other,'commit','-qm','secondary has no policy');
const rpc=new Rpc(root);
try {
await rpc.prompt('/verify-status');
writeFileSync(join(other,'unrelated.go'),'package unrelated\n');
const start=rpc.rows.length;
await rpc.prompt('FIXTURE []');
const unrelated=rpc.rows.slice(start);
assert(unrelated.some(r=>r.type==='agent_settled'));
assert(!unrelated.some(r=>r.method==='setStatus' && r.statusText?.includes('BLOCK')));
assert(!unrelated.some(r=>r.type==='entry_appended' && r.entry?.customType==='path-verification'));
assert(!unrelated.some(r=>r.method==='notify' && r.message?.includes('unrelated.go')));
assert.equal(state(other),null);
writeFileSync(join(other,'src/checked.txt'),'sensitive-source-bytes');
const relevantStart=rpc.rows.length;
await rpc.prompt('/verify-status');
const relevant=rpc.rows.slice(relevantStart);
assert(relevant.some(r=>r.method==='setStatus' && r.statusText?.includes('BLOCK')));
assert(relevant.some(r=>r.method==='notify' && r.message?.includes('Rules config missing for relevant changes')));
assert(!relevant.some(r=>r.method==='notify' && r.message?.includes('sensitive-source-bytes')));
assert.equal(state(other),null);
} finally {await rpc.close(); rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});}
});
test('removing a preexisting secondary policy blocks even with no matching edits',async()=>{
const root=fixture([command('true')]); const other=join(root,'other');
git(root,'worktree','add','-qb','other',other);
const rpc=new Rpc(root);
try {
await rpc.prompt('/verify-status');
rmSync(join(other,'.pi/verification-rules.json'));
const start=rpc.rows.length;
await rpc.prompt('/verify-status');
const rows=rpc.rows.slice(start);
assert(rows.some(r=>r.method==='setStatus' && r.statusText?.includes('BLOCK')));
assert(rows.some(r=>r.method==='notify' && r.message?.includes('removed since baseline')));
} finally {await rpc.close(); rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});}
});
test('minimal skill config is valid but blocks without runner',async()=>{
  await withRpc([{type:'skill',name:'fixture'}],async({rpc,root,receipts})=>{
    const row=await rpc.steps([{action:'run',key:keyFor(root)}]);
    assert.match(JSON.stringify(row),/missing deterministic runner/,JSON.stringify(rpc.rows.filter(r=>r.method==='notify')));
    assert.deepEqual(receipts(),[]);
  });
});

test('saved session restart retains original secondary policy even without receipts or trust', async () => {
const root=fixture([command('true')]); const other=root+'-other'; git(root,'worktree','add','-qb','other',other);
let rpc=new Rpc(root,{},true);
try {
await rpc.prompt('/verify-status');
assert.equal(state(other),null);
writeFileSync(join(other,'src/checked.txt'),'changed');
writeFileSync(join(other,'.pi/verification-rules.json'),JSON.stringify({version:1,rules:[]}));
await rpc.prompt('/verify-status');
await rpc.close(); rpc=new Rpc(root,{},true);
const start=rpc.rows.length; await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
assert(rpc.rows.slice(start).some(r=>r.method==='notify'&&r.message?.includes('not explicitly trusted')));
} finally { await rpc.close();rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true}); }
});
test('discovered skill content always invalidates explicit approval without dependencies',async()=>{
await withRpc([{...skill('true'),dependencies:[]}],async({rpc,root,receipts})=>{
const key=keyFor(root);
writeFileSync(join(root,'.agents/skills/fixture/SKILL.md'),'---\nname: fixture\ndescription: Fixture\n---\nChanged instructions after trust.\n');
const results=await rpc.steps([{action:'preflight',key,evidence},{action:'run',key},{action:'postflight',key,evidence}]);
assert.notEqual(receipts()[0]?.state,'passed');
assert(results.every(r=>JSON.stringify(r.result).includes('BLOCK')));
await rpc.prompt('/verify-trust');
await rpc.steps([{action:'preflight',key,evidence},{action:'run',key},{action:'postflight',key,evidence}]);
assert.equal(receipts()[0]?.state,'passed');
assert.match(receipts()[0]?.preflightHash,/^[a-f0-9]{64}$/);
assert.match(receipts()[0]?.postflightHash,/^[a-f0-9]{64}$/);
assert.match(receipts()[0]?.skillFingerprint,/^[a-f0-9]{64}$/);
assert.equal(receipts()[0]?.commandRef,'skill:fixture:runner');
assert.equal(receipts()[0]?.cwd,'.');
assert.equal(receipts()[0]?.timeoutSeconds,2);
assert.equal(receipts()[0]?.timedOut,false);
assert.equal(receipts()[0]?.cancelled,false);
assert.equal(receipts()[0]?.exitCode,0);
assert(!JSON.stringify(receipts()).includes('Changed instructions'));
});
});
test('Pi custom project discovery maps to corresponding target worktree',async()=>{
const root=fixture([{...skill('true'),dependencies:[]}]);
mkdirSync(join(root,'workflow-skills'),{recursive:true});
writeFileSync(join(root,'workflow-skills/SKILL.md'),readFileSync(join(root,'.agents/skills/fixture/SKILL.md')));
rmSync(join(root,'.agents/skills/fixture'),{recursive:true});
writeFileSync(join(root,'.pi/settings.json'),JSON.stringify({skills:['../workflow-skills']}));
git(root,'add','.');git(root,'commit','-qm','custom skill path');
const other=root+'-other';git(root,'worktree','add','-qb','other',other);
const rpc=new Rpc(root);
try {
await rpc.prompt('/verify-status');
assert(JSON.stringify(await rpc.send('get_commands')).includes('skill:fixture'));
writeFileSync(join(other,'src/checked.txt'),'changed');
await rpc.prompt('/verify-trust '+other);
await rpc.steps([{action:'preflight',key:keyFor(other),worktree:other,evidence},{action:'run',key:keyFor(other),worktree:other},{action:'postflight',key:keyFor(other),worktree:other,evidence}]);
assert.equal(Object.values(state(other).receipts)[0]?.state,'passed');
writeFileSync(join(other,'workflow-skills/SKILL.md'),readFileSync(join(other,'workflow-skills/SKILL.md'),'utf8')+'\nChanged target instructions\n');
const start=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
rmSync(join(other,'workflow-skills/SKILL.md'));
symlinkSync(join(root,'workflow-skills/SKILL.md'),join(other,'workflow-skills/SKILL.md'));
const escaped=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(escaped).some(r=>r.method==='notify'&&/symlink|escapes target worktree/.test(r.message??'')));
assert(rpc.rows.slice(escaped).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
} finally {await rpc.close();rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});}
});
test('Pi user-discovered skill uses canonical external source and invalidates trust on edit',async()=>{
const root=fixture([{...skill('true'),dependencies:[]}]);
rmSync(join(root,'.agents/skills/fixture'),{recursive:true});
const agent=mkdtempSync(join(tmpdir(),'pv-agent-'));
mkdirSync(join(agent,'skills/fixture'),{recursive:true});
const file=join(agent,'skills/fixture/SKILL.md');
writeFileSync(file,'---\nname: fixture\ndescription: User fixture skill\n---\nReview local inputs.\n');
const rpc=new Rpc(root,{PI_CODING_AGENT_DIR:agent});
try {
await rpc.prompt('/verify-status');
assert(JSON.stringify(await rpc.send('get_commands')).includes('skill:fixture'));
writeFileSync(join(root,'src/checked.txt'),'changed');await rpc.prompt('/verify-trust');
const key=keyFor(root);
await rpc.steps([{action:'preflight',key,evidence},{action:'run',key},{action:'postflight',key,evidence}]);
assert.equal(Object.values(state(root).receipts)[0]?.state,'passed');
writeFileSync(file,readFileSync(file,'utf8')+'\nChanged instructions.\n');
const start=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
} finally {await rpc.close();rmSync(root,{recursive:true,force:true});rmSync(agent,{recursive:true,force:true});}
});
test('verify-rules displays actual configured checks and matching paths, without receipt command text',async()=>{
await withRpc([command('printf private-fixture-command')],async({rpc,root,receipts})=>{
const start=rpc.rows.length;await rpc.prompt('/verify-rules');
const notice=rpc.rows.slice(start).filter(r=>r.method==='notify').map(r=>r.message).join('\n');
assert.match(notice,/src\/\*\*/);
assert.match(notice,/private-fixture-command/);
await rpc.steps([{action:'run',key:keyFor(root)}]);
assert.equal(receipts()[0]?.commandRef,`command:${keyFor(root)}`);
assert.match(receipts()[0]?.commandHash,/^[a-f0-9]{64}$/);
assert(!JSON.stringify(receipts()).includes('private-fixture-command'));
});
});
test('detached revision cannot inherit explicit trust from a different commit',async()=>{
const root=fixture([command('true')]);
git(root,'checkout','--detach','-q');
const rpc=new Rpc(root);
try {
await rpc.prompt('/verify-status');writeFileSync(join(root,'src/checked.txt'),'changed');
await rpc.prompt('/verify-trust');await rpc.steps([{action:'run',key:keyFor(root)}]);
assert.equal(Object.values(state(root).receipts)[0]?.state,'passed');
git(root,'add','src/checked.txt');git(root,'commit','-qm','different detached revision');
const start=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
assert(rpc.rows.slice(start).some(r=>r.method==='notify'&&r.message?.includes('not explicitly trusted')));
}finally{await rpc.close();rmSync(root,{recursive:true,force:true});}
});
test('missing required skill may be trusted as unavailable but stays blocked and incomplete',async()=>{
const root=fixture([{...skill('true'),dependencies:[]}]);const rpc=new Rpc(root);
try {
await rpc.prompt('/verify-status');writeFileSync(join(root,'src/checked.txt'),'changed');
rmSync(join(root,'.agents/skills/fixture/SKILL.md'));
await rpc.prompt('/verify-trust');
assert.match(state(root)?.approvedConfig,/^[a-f0-9]{64}$/);
const result=await rpc.steps([{action:'preflight',key:keyFor(root),evidence},{action:'run',key:keyFor(root)}]);
assert(result.every(row=>JSON.stringify(row.result).includes('BLOCK')));
const start=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(row=>row.method==='notify' && row.message?.includes('REQUIRED BLOCKED') && row.message?.includes('unavailable')));
assert(rpc.rows.slice(start).some(row=>row.method==='setStatus' && row.statusText?.includes('1 required')));
}finally{await rpc.close();rmSync(root,{recursive:true,force:true});}
});
for (const mode of ['unmatched','advisory','unchanged']) test(`unavailable ${mode} skill does not block unrelated required checks`,async()=>{
const check=command('true');const root=fixture([check]);
const policyPath=join(root,'.pi/verification-rules.json');
const policy=JSON.parse(readFileSync(policyPath,'utf8'));
policy.rules.push({id:'unavailable',paths:[mode==='advisory'?'src/**':'other/**'],required:mode!=='advisory',checks:[{type:'skill',name:'nonexistent-review-fixture',runner:{command:'true',cwd:'.',timeoutSeconds:2}}]});
writeFileSync(policyPath,JSON.stringify(policy));git(root,'add','.');git(root,'commit','-qm','missing skill policy');
const rpc=new Rpc(root);
try {
await rpc.prompt('/verify-status');
if (mode!=='unchanged') {
writeFileSync(join(root,'src/checked.txt'),'changed');await rpc.prompt('/verify-trust');
assert.match(state(root)?.approvedConfig,/^[a-f0-9]{64}$/);
const result=await rpc.steps([{action:'run',key:awaitKey(check)}]);
assert.match(JSON.stringify(result),/PASSED command/);
assert.equal(state(root).receipts[awaitKey(check)]?.state,'passed');
}
const start=rpc.rows.length;await rpc.prompt('/verify-status');
const rows=rpc.rows.slice(start);
assert(!rows.some(row=>row.method==='setStatus' && row.statusText?.includes('BLOCK')));
const notice=rows.filter(row=>row.method==='notify').map(row=>row.message).join('\n');
if(mode==='advisory') assert.match(notice,/ADVISORY BLOCKED.*unavailable/s);
else assert.doesNotMatch(notice,/REQUIRED BLOCKED|ADVISORY BLOCKED/);
if(mode==='unchanged') assert.match(notice,/0 check\(s\) NOT APPLICABLE/);
assert(!rows.some(row=>row.type==='extension_ui_request' && row.method==='confirm'));
}finally{await rpc.close();rmSync(root,{recursive:true,force:true});}
});
test('skill discovered after trust of unavailable identity needs fresh explicit approval',async()=>{
const root=fixture([{...skill('true'),dependencies:[]}]);rmSync(join(root,'.agents/skills/fixture'),{recursive:true});
let rpc=new Rpc(root,{},true);
try {
await rpc.prompt('/verify-status');writeFileSync(join(root,'src/checked.txt'),'changed');await rpc.prompt('/verify-trust');
const firstTrust=state(root).approvedConfig;
mkdirSync(join(root,'.agents/skills/fixture'),{recursive:true});
writeFileSync(join(root,'.agents/skills/fixture/SKILL.md'),'---\nname: fixture\ndescription: Fixture skill\n---\nReview the fixture.\n');
await rpc.close();rpc=new Rpc(root,{},true);
assert(JSON.stringify(await rpc.send('get_commands')).includes('skill:fixture'));
const key=keyFor(root);
const start=rpc.rows.length;const blocked=await rpc.steps([{action:'preflight',key,evidence},{action:'run',key},{action:'postflight',key,evidence}]);
assert(blocked.every(row=>JSON.stringify(row.result).includes('BLOCK')));
await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(row=>row.method==='notify' && row.message?.includes('not explicitly trusted')));
assert.notEqual(state(root).receipts[key]?.state,'passed');
await rpc.prompt('/verify-trust');assert.notEqual(state(root).approvedConfig,firstTrust);
await rpc.steps([{action:'preflight',key,evidence},{action:'run',key},{action:'postflight',key,evidence}]);
assert.equal(state(root).receipts[key]?.state,'passed');
}finally{await rpc.close();rmSync(root,{recursive:true,force:true});}
});
test('newly discovered secondary baseline policy survives /reload and saved restart',async()=>{
const root=fixture([command('true')]);const other=root+'-other';let rpc=new Rpc(root,{},true);
try {
await rpc.prompt('/verify-status');
git(root,'worktree','add','-qb','other',other);
await rpc.prompt('/verify-status');
assert.equal(state(other),null);
writeFileSync(join(other,'src/checked.txt'),'changed');
writeFileSync(join(other,'.pi/verification-rules.json'),JSON.stringify({version:1,rules:[]}));
const first=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(first).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
await rpc.prompt('/reload');
const reloaded=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(reloaded).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
await rpc.close();rpc=new Rpc(root,{},true);
const restarted=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(restarted).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
}finally{await rpc.close();rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});}
});
test('legacy saved secondary baseline without policy identity fails closed on resume',async()=>{
const root=fixture([command('true')]);const other=root+'-other';git(root,'worktree','add','-qb','other',other);
let rpc=new Rpc(root,{},true);
try {
await rpc.prompt('/verify-status');await rpc.close();
const dir=git(root,'rev-parse','--path-format=absolute','--git-dir')+'/pi-path-verification';
const file=join(dir,readdirSync(dir).find(name=>name.endsWith('.json')));
const previous=JSON.parse(readFileSync(file,'utf8'));delete previous.baselineConfigs;
writeFileSync(file,JSON.stringify(previous));
writeFileSync(join(other,'src/checked.txt'),'changed');
writeFileSync(join(other,'.pi/verification-rules.json'),JSON.stringify({version:1,rules:[]}));
rpc=new Rpc(root,{},true);
const start=rpc.rows.length;await rpc.prompt('/verify-status');
assert(rpc.rows.slice(start).some(r=>r.method==='setStatus'&&r.statusText?.includes('BLOCK')));
assert(rpc.rows.slice(start).some(r=>r.method==='notify'&&r.message?.includes('lacks original policy identity')));
}finally{await rpc.close();rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});}
});
test('settlement with missing session root reports fault once without stale detail', async () => {
  const root = fixture([command('true')]);
  const other = root + '-other';
  git(root, 'worktree', 'add', '-qb', 'other', other);
  let rpc = new Rpc(root, {}, true);
  try {
    await rpc.prompt('/verify-status');
    await rpc.close();
    git(root, 'worktree', 'remove', '--force', other);
    rpc = new Rpc(root, {}, true);
    const start = rpc.rows.length;
    await rpc.steps([{ action: 'status' }]);
    const entries = rpc.rows.slice(start).filter(r => r.type === 'entry_appended' && r.entry?.customType === 'path-verification');
    assert.equal(entries.length, 1);
    assert.equal(entries[0].entry.content, `BLOCK: Session worktree missing: ${other}`);
    assert(!entries[0].entry.content.startsWith('BLOCK: BLOCK:'));
  } finally {
    await rpc.close();
    rmSync(other, { recursive: true, force: true });
    rmSync(root, { recursive: true, force: true });
  }
});
