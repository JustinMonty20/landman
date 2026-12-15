import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync, spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync, copyFileSync, existsSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { once } from 'node:events';

const ext = resolve('.pi/extensions/path-verification/index.ts');
const cfg = resolve('.pi/verification-rules.json');
const skill = resolve('.agents/skills/verify-tfe/SKILL.md');
const git = (dir, ...args) => spawnSync('git',['-C',dir,...args],{encoding:'utf8',stdio:'pipe'});
const repo = () => {
  const root=mkdtempSync(join(tmpdir(),'pv-rpc-test-'));
  assert.equal(git(root,'init','-q').status,0);
  git(root,'config','user.name','Fixture');git(root,'config','user.email','fixture@example.invalid');
  mkdirSync(join(root,'.pi'),{recursive:true});mkdirSync(join(root,'.agents/skills/verify-tfe'),{recursive:true});mkdirSync(join(root,'infra/terraform'),{recursive:true});
  copyFileSync(cfg,join(root,'.pi/verification-rules.json'));copyFileSync(skill,join(root,'.agents/skills/verify-tfe/SKILL.md'));
  writeFileSync(join(root,'infra/terraform/main.tf'),'original');
  git(root,'add','.');assert.equal(git(root,'commit','-qm','base').status,0);
  return root;
};
test('Pi 1.8.0 RPC loads project skill and extension; explicit trust approval, no runner or AWS',async t=>{
  const root=repo();
  const other=root+'-other';
  assert.equal(git(root,'worktree','add','-qb','other',other).status,0);
  const child=spawn('pi',['--mode','rpc','--offline','--approve','--no-session','--no-context-files','--no-mcp','--no-extensions','-e',ext],{cwd:root,stdio:['pipe','pipe','pipe']});
  const notices=[];let buffer='';let pending=new Map();let errors='';
  child.stderr.on('data',chunk=>{errors+=chunk.toString();});
  child.stdout.on('data',chunk=>{
    buffer+=chunk.toString();let cut;
    while((cut=buffer.indexOf('\n'))>=0){
      const row=JSON.parse(buffer.slice(0,cut));buffer=buffer.slice(cut+1);
      if(row.type==='extension_ui_request'){
        if(row.method==='notify' || row.method==='setStatus') notices.push(row);
        if(row.method==='confirm') child.stdin.write(JSON.stringify({type:'extension_ui_response',id:row.id,confirmed:true})+'\n');
      }
      if(row.type==='response' && pending.has(row.id)){pending.get(row.id)(row);pending.delete(row.id);}
    }
  });
  const prompt=(id,message)=>new Promise(resolve=>{pending.set(id,resolve);child.stdin.write(JSON.stringify({id,type:'prompt',message})+'\n');}).then(row=>({row,notices:notices.splice(0)}));
  try {
    const initial=await prompt('initial','/verify-status');
    assert.equal(initial.row.data.disposition,'handled');
    assert(initial.notices.some(n=>n.method==='setStatus'));
    writeFileSync(join(root,'infra/terraform/main.tf'),'changed');
    const pendingStatus=await prompt('pending','/verify-status');
    assert(pendingStatus.notices.some(n=>n.method==='notify' && n.message.includes('not explicitly trusted')));
    await prompt('trust','/verify-trust');
    const approved=await prompt('approved','/verify-status');
    assert(approved.notices.some(n=>n.method==='notify' && n.message.includes('REQUIRED PENDING')));
    const skillFile=join(root,'.agents/skills/verify-tfe/SKILL.md');
    const before=readFileSync(skillFile,'utf8');
    writeFileSync(skillFile,before+'\n# Changed instructions\n');
    const skillChanged=await prompt('skill-changed','/verify-status');
    assert(skillChanged.notices.some(n=>n.method==='notify' && n.message.includes('not explicitly trusted')));
    writeFileSync(skillFile,before);
    writeFileSync(join(root,'.pi/verification-rules.json'),JSON.stringify({version:1,rules:[]}));
    const weakened=await prompt('weakened','/verify-status');
    assert(weakened.notices.some(n=>n.method==='notify' && n.message.includes('not explicitly trusted')));
    assert(weakened.notices.some(n=>n.method==='setStatus' && n.statusText.includes('BLOCK')));
    rmSync(join(root,'.pi/verification-rules.json'));
    const removed=await prompt('removed','/verify-status');
    assert(removed.notices.some(n=>n.method==='notify' && n.message.includes('Rules config missing')));
    assert(!existsSync(join(other,'.git','pi-path-verification')));
    assert.equal(errors,'');
  }finally{
    child.stdin.end();await once(child,'exit');rmSync(other,{recursive:true,force:true});rmSync(root,{recursive:true,force:true});
  }
});
