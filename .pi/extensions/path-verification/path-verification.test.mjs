import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, mkdirSync, rmSync, readFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { parseRules, applicable, plan, matches } from './rules.ts';
import { capture, createdBaseline, changes, fingerprint, identity } from './changes.ts';
import { newState, save, load, receiptState } from './receipts.ts';
import { complete, nextContinuation } from './verification.ts';
const git = (root, ...args) => execFileSync('git', ['-C',root,...args], {encoding:'utf8'}).trim();
const fixture = () => {
  const dir = mkdtempSync(join(tmpdir(), 'pi-path-test-'));
  git(dir,'init','-q'); git(dir,'config','user.email','test@example.invalid'); git(dir,'config','user.name','Test');
  mkdirSync(join(dir,'infra','terraform'),{recursive:true});
  writeFileSync(join(dir,'infra','terraform','main.tf'),'a');
  writeFileSync(join(dir,'infra','terraform','sibling.tf'),'b');
  git(dir,'add','.');git(dir,'commit','-qm','base');
  return dir;
};
const rules = parseRules({version:1,rules:[{id:'terraform',paths:['infra/terraform/**','.agents/skills/verify-tfe/**'],exclude:['infra/terraform/ignored/**'],inputs:['infra/terraform/**'],required:true,checks:[{type:'command',command:'true',cwd:'.',timeoutSeconds:2},{type:'skill',name:'verify-tfe',runner:{command:'true',cwd:'.',timeoutSeconds:2},dependencies:['.agents/skills/verify-tfe/**']}]}]});
test('strict versioned rules, glob path matching, order and dedup',()=>{
  for (const invalid of [{...rules,version:2},{...rules,extra:1},{version:1,rules:[{...rules.rules[0],unknown:1}]},{version:1,rules:[{...rules.rules[0],checks:[{type:'shell',command:'true'}]}]}]) assert.throws(()=>parseRules(invalid));
  assert.throws(()=>parseRules({version:1,rules:[{...rules.rules[0],paths:['../secrets/**']}]}),/relative/);
  assert.throws(()=>parseRules({version:1,rules:[{...rules.rules[0],checks:[{type:'command',command:'ok',cwd:'.',timeoutSeconds:0}]}]}),/timeoutSeconds/);
  assert.equal(matches('infra/terraform/**','infra/terraform/a.tf'),true);
  assert.equal(matches('infra/terraform/**','infra/terraform/sub/a.tf'),true);
  assert.equal(matches('infra/terraform/**','infra/db/a.tf'),false);
  assert.equal(applicable(rules,['infra/terraform/ignored/file.tf']).length,0);
  assert.equal(plan(applicable(rules,['infra/terraform/main.tf','infra/terraform/sibling.tf'])).length,2);
  const repeated = parseRules({version:1,rules:[rules.rules[0],{...rules.rules[0],id:'second',required:false}]});
  assert.deepEqual(plan(applicable(repeated,['infra/terraform/main.tf'])).map(c=>c.rules),[['terraform','second'],['terraform','second']]);
});
test('git authority covers unstaged, staged, deletion, untracked, rename, commits and no unrelated change',()=>{
  const dir=fixture();try {
    const baseline=capture(dir);
    assert.equal(identity(join(dir,'infra','terraform')).root,dir);
    assert.deepEqual(changes(baseline),[]);
    writeFileSync(join(dir,'infra','terraform','main.tf'),'new');
    assert.deepEqual(changes(baseline),['infra/terraform/main.tf']);
    git(dir,'add','.');assert.deepEqual(changes(baseline),['infra/terraform/main.tf']);
    git(dir,'commit','-qm','edited');assert.deepEqual(changes(baseline),['infra/terraform/main.tf']);
    git(dir,'mv','infra/terraform/sibling.tf','infra/terraform/renamed.tf');
    assert(changes(baseline).includes('infra/terraform/renamed.tf'));
    assert(changes(baseline).includes('infra/terraform/sibling.tf'));
    git(dir,'commit','-qm','renamed');
    assert(changes(baseline).includes('infra/terraform/sibling.tf'));
    writeFileSync(join(dir,'infra','terraform','fresh.tf'),'untracked');assert(changes(baseline).includes('infra/terraform/fresh.tf'));
    git(dir,'rm','infra/terraform/main.tf');assert(changes(baseline).includes('infra/terraform/main.tf'));
    writeFileSync(join(dir,'README.md'),'unrelated');assert(!applicable(rules,['README.md']).length);
  }finally{rmSync(dir,{recursive:true,force:true});}
});
test('new worktree created and edited in one shell invocation is not swallowed',()=>{
  const dir=fixture();try {
    const newRoot=join(dir,'new-worktree');
    git(dir,'worktree','add','-qb','new-worktree',newRoot);
    writeFileSync(join(newRoot,'infra','terraform','main.tf'),'edited immediately');
    const base=createdBaseline(newRoot);
    assert.deepEqual(changes(base),['infra/terraform/main.tf']);
    git(newRoot,'add','.');git(newRoot,'commit','-qm','edited before discovery');
    assert.deepEqual(changes(base),['infra/terraform/main.tf']);
  }finally{rmSync(dir,{recursive:true,force:true});}
});
test('preexisting dirty files are not claimed, but subsequent edits are',()=>{
  const dir=fixture();try {
    writeFileSync(join(dir,'infra','terraform','main.tf'),'operator');
    const base=capture(dir);assert.deepEqual(changes(base),[]);
    writeFileSync(join(dir,'infra','terraform','main.tf'),'operator plus work');
    assert.deepEqual(changes(base),['infra/terraform/main.tf']);
  }finally{rmSync(dir,{recursive:true,force:true});}
});
test('fingerprints include unchanged relevant siblings and staged content but exclude unrelated files',()=>{
  const dir=fixture();try {
    const key=['infra/terraform/**'];const first=fingerprint(dir,key,'config');
    writeFileSync(join(dir,'README.md'),'x');assert.equal(fingerprint(dir,key,'config'),first);
    writeFileSync(join(dir,'infra','terraform','sibling.tf'),'c');assert.notEqual(fingerprint(dir,key,'config'),first);
    const second=fingerprint(dir,key,'config');git(dir,'add','.');assert.notEqual(fingerprint(dir,key,'config'),second);
    assert.notEqual(fingerprint(dir,key,'other config'),fingerprint(dir,key,'config'));
  }finally{rmSync(dir,{recursive:true,force:true});}
});
test('fingerprint Git process count does not grow with the number of files',()=>{
  const dir=fixture();
  try {
    for(let i=0;i<24;i++) writeFileSync(join(dir,'infra','terraform',`file-${i}.tf`),'input');
    git(dir,'add','.');
    const bin=join(dir,'.git','bin'),log=join(dir,'.git','git-calls');
    mkdirSync(bin);
    writeFileSync(join(bin,'git'),'#!/bin/sh\nprintf "call\\n" >> "$PV_GIT_LOG"\nexec "$PV_REAL_GIT" "$@"\n',{mode:0o755});
    const realGit=execFileSync('sh',['-c','command -v git'],{encoding:'utf8'}).trim();
    execFileSync(process.execPath,['--input-type=module','-e',
      `import { fingerprint } from ${JSON.stringify(new URL('./changes.ts',import.meta.url).href)}; fingerprint(${JSON.stringify(dir)},['infra/terraform/**'],'config');`],
      {env:{...process.env,PATH:bin+':'+process.env.PATH,PV_GIT_LOG:log,PV_REAL_GIT:realGit}});
    const calls=readFileSync(log,'utf8').trim().split('\n').length;
    assert(calls<=3,`Expected at most 3 Git processes, got ${calls}`);
  } finally {rmSync(dir,{recursive:true,force:true});}
});
test('batched fingerprints preserve index bytes, unusual names, deletions and conflict stages',()=>{
  const dir=fixture();
  const hash=data=>createHash('sha256').update(data).digest('hex');
  const expected=()=>{
    const names=raw=>raw.toString('utf8').split('\0').filter(Boolean);
    const paths=new Set([...names(execFileSync('git',['-C',dir,'ls-files','--cached','--others','--exclude-standard','-z'])),...names(execFileSync('git',['-C',dir,'ls-tree','-r','--name-only','-z','HEAD']))]);
    const parts=['config',''];
    for(const path of [...paths].filter(p=>matches('infra/terraform/**',p)).sort()) {
      let content='absent';try {content=hash(readFileSync(join(dir,path)));} catch(error) {if(error.code!=='ENOENT') throw error;}
      parts.push(path,content,hash(execFileSync('git',['-C',dir,'ls-files','--stage','-z','--',path])));
    }
    return hash(parts.join('\0'));
  };
  const check=()=>assert.equal(fingerprint(dir,['infra/terraform/**'],'config'),expected());
  try {
    for(const name of ['with space.tf','with\ttab.tf','with\nnewline.tf','é.tf']) writeFileSync(join(dir,'infra','terraform',name),'input');
    check();git(dir,'add','.');check();
    rmSync(join(dir,'infra','terraform','sibling.tf'));check();
    const oid=git(dir,'rev-parse','HEAD:infra/terraform/main.tf');
    execFileSync('git',['-C',dir,'update-index','--index-info'],{input:`0 ${'0'.repeat(40)}\tinfra/terraform/main.tf\n100644 ${oid} 1\tinfra/terraform/main.tf\n100644 ${oid} 2\tinfra/terraform/main.tf\n100644 ${oid} 3\tinfra/terraform/main.tf\n`});
    check();
  } finally {rmSync(dir,{recursive:true,force:true});}
});
test('continuation permits one retry per unchanged input fingerprint',()=>{
  const first=nextContinuation({fingerprint:'',attempts:0},'inputs');
  assert.equal(first.continue,true);
  assert.equal(nextContinuation(first,'inputs').continue,false);
  assert.equal(nextContinuation(first,'new inputs').continue,true);
});
test('machine result distinguishes failed exit, missing marker, cancellation, stale inputs and skill runner pending review',()=>{
  const source={fingerprint:'f',configHash:'c',worktree:'w',common:'g',checkKey:'k'};
  const result={isError:false,exitCode:0,aborted:false,changed:false,durationMs:10,outputHash:'hash'};
  assert.equal(complete(result,source,false).state,'passed');
  assert.equal(complete(result,source,true).reason,'Runner passed; postflight pending');
  assert.equal(complete({...result,exitCode:7,isError:true},source,false).reason,'Exit 7');
  assert.equal(complete({...result,exitCode:undefined,isError:true},source,false).state,'failed');
  assert.equal(complete({...result,aborted:true},source,false).reason,'Cancelled');
  assert.equal(complete({...result,changed:true},source,false).state,'stale');
});
test('per-worktree private receipt and baseline survive reload and stale correctly',()=>{
  const dir=fixture();try {
    const other=join(dir,'other'); git(dir,'worktree','add','-qb','other',other);
    const a=newState(capture(dir),'config'),b=newState(capture(other),'config');
    save(dir,'session-a',a);save(other,'session-a',b);
    assert.notEqual(identity(dir).gitdir,identity(other).gitdir);
    assert.deepEqual(load(dir,'session-a'),a);assert.deepEqual(load(other,'session-a'),b);
    assert.equal(load(dir,'session-b'),undefined);
    const passed={state:'passed',fingerprint:'one',configHash:'config',worktree:dir,checkKey:'x'};
    assert.equal(receiptState(passed,'one','config',dir),'passed');
    assert.equal(receiptState(passed,'two','config',dir),'stale');
    assert.equal(receiptState(passed,'one','config',other),'stale');
    assert.equal(receiptState(undefined,'one','config',dir),'pending');
  }finally{rmSync(dir,{recursive:true,force:true});}
});
