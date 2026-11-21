import {test} from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,mkdirSync,writeFileSync,existsSync,rmSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {createRun,pruneRuns} from './runtime-paths.mjs';

test('run retention deletes only marked inactive generated runs and preserves operator state',()=>{
 const root=mkdtempSync(join(tmpdir(),'sentinel-run-retention-'));
 try{
  const folder=join(root,'.sentinel','demo','logs');mkdirSync(folder,{recursive:true});
  const demo=join(root,'.sentinel','demo');mkdirSync(demo,{recursive:true});writeFileSync(join(demo,'accounts.db'),'keep');
  const unmarked=join(folder,'desktop-demo-unmarked');mkdirSync(unmarked);writeFileSync(join(unmarked,'operator.txt'),'keep');
  for(let i=1;i<=4;i++){const p=join(folder,`desktop-demo-${i}`);mkdirSync(p);writeFileSync(join(p,'generated-run.json'),JSON.stringify({kind:'sentinel-generated-run',category:'logs',prefix:'desktop-demo',pid:i,created:i,target:demo}));}
  pruneRuns(root,'logs','desktop-demo',1,pid=>pid===1);
  assert.ok(existsSync(join(folder,'desktop-demo-1')),'active run removed');assert.ok(!existsSync(join(folder,'desktop-demo-2')));assert.ok(!existsSync(join(folder,'desktop-demo-3')));assert.ok(existsSync(join(folder,'desktop-demo-4')));assert.ok(existsSync(unmarked));assert.ok(existsSync(join(demo,'accounts.db')));
  assert.throws(()=>pruneRuns(root,'demo','anything'),/category/);
  assert.throws(()=>pruneRuns(root,'logs','desktop-demo',NaN),/category/);
  assert.ok(createRun(root,'checks','verification').startsWith(join(root,'.sentinel','shared','checks')));
 }finally{rmSync(root,{recursive:true,force:true})}
});
