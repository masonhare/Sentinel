const {test}=require('node:test');const assert=require('node:assert/strict');const {mkdtempSync,writeFileSync,readFileSync,existsSync,statSync}=require('node:fs');const {tmpdir}=require('node:os');const {join}=require('node:path');const {recoverCollectorLock}=require('../lib/collector-lock.cjs');
function fixture(){const directory=mkdtempSync(join(tmpdir(),'sentinel-lock-')),database=join(directory,'collector.db'),lock=database+'.collector.lock';writeFileSync(database,'saved network history');writeFileSync(lock,'1234\n');return {database,lock};}
test('recovers a collector PID reused by Chrome without touching the process or database',async()=>{
 const {lock,database}=fixture();const calls=[];await recoverCollectorLock(lock,{platform:'win32',probe:pid=>calls.push(pid),inspect:async()=>({name:'chrome.exe',created:new Date().toISOString()})});assert.deepEqual(calls,[1234]);assert.equal(existsSync(lock),false);assert.equal(readFileSync(database,'utf8'),'saved network history');
});
test('preserves a lock owned by an active collector',async()=>{
 const {lock}=fixture();await assert.rejects(recoverCollectorLock(lock,{platform:'win32',probe:()=>{},inspect:async()=>({name:'sentinel-collector.exe',created:'2000-01-01T00:00:00Z'})}),/Another Sentinel instance/);assert.equal(existsSync(lock),true);
});
test('recognizes a reused PID even when the new process is another collector',async()=>{
 const {lock}=fixture();const created=new Date(statSync(lock).mtimeMs+10000).toISOString();await recoverCollectorLock(lock,{platform:'win32',probe:()=>{},inspect:async()=>({name:'sentinel-collector.exe',created})});assert.equal(existsSync(lock),false);
});
test('does not remove a lock if inspection fails or its owner cannot be identified',async()=>{
 for(const inspect of [async()=>{throw new Error('access denied');},async()=>({})]){const {lock}=fixture();await assert.rejects(recoverCollectorLock(lock,{platform:'win32',probe:()=>{},inspect}));assert.equal(existsSync(lock),true);}
});
test('does not remove a marker replaced while process inspection was running',async()=>{
 const {lock}=fixture();await assert.rejects(recoverCollectorLock(lock,{platform:'win32',probe:()=>{},inspect:async()=>{writeFileSync(lock,'9876\n');return {name:'chrome.exe'};}}),/state changed/);assert.equal(readFileSync(lock,'utf8'),'9876\n');
});
test('recovers confirmed dead processes and rejects malformed PID markers',async()=>{
 const {lock}=fixture();await recoverCollectorLock(lock,{probe:()=>{const err=new Error('dead');err.code='ESRCH';throw err;}});assert.equal(existsSync(lock),false);writeFileSync(lock,'not a PID');await assert.rejects(recoverCollectorLock(lock),/invalid/);assert.equal(existsSync(lock),true);
});
