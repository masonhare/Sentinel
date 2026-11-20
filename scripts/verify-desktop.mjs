// Real portal + collector process verification, isolated from the user's data.
// node scripts/verify-desktop.mjs [--live] (--live needs a capture-capable host).
import assert from 'node:assert/strict';
import { mkdirSync, writeFileSync, readFileSync, existsSync } from 'node:fs';
import { resolve, join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { launchDesktop, removeOwnedLock } from './start-desktop.mjs';
import { stopProcesses, assertPortFree } from './start-dev.mjs';
const root=resolve(import.meta.dirname,'..');
const dir=join(root,'.sentinel',`desktop-verification-${Date.now()}`);mkdirSync(dir,{recursive:true});
const settings={port:18083,dataDir:join(dir,'portal'),binDir:join(dir,'bin'),database:join(dir,'collection.db'),credentialFile:join(dir,'collector-key.txt')};
const settingsPath=join(dir,'desktop-launch.json');writeFileSync(settingsPath,JSON.stringify(settings));
process.env.SENTINEL_DESKTOP_CONFIG=settingsPath;
const origin=`http://127.0.0.1:${settings.port}`;
let cookie='',csrf='',workspace='';
async function api(path,data){
 const r=await fetch(origin+'/api/portal/'+path,{method:data===undefined?'GET':'POST',headers:{Origin:origin,...(cookie?{Cookie:cookie}:{}),'X-Sentinel-CSRF':csrf,'X-Sentinel-Workspace':workspace,'Content-Type':'application/json'},body:data===undefined?undefined:JSON.stringify(data),signal:AbortSignal.timeout(8000)});
 const set=r.headers.get('set-cookie');if(set)cookie=set.split(';')[0];
 const value=await r.json();assert.equal(r.status,200,`${path}: ${JSON.stringify(value)}`);if(value.csrf)csrf=value.csrf;return value;
}
async function until(fn,timeout=120000){const deadline=Date.now()+timeout;let last;while(Date.now()<deadline){try{const result=await fn();if(result)return result;}catch(e){last=e;}await sleep(250);}throw last || new Error('verification timed out');}
async function session(demo,verify){
 const children=[],controller=new AbortController();let failure;
 const running=launchDesktop(root,{demoSeed:demo,open:false,check:false},children,controller.signal).catch(e=>{if(!controller.signal.aborted)failure=e;});
 try{
  await until(async()=>{if(failure)throw failure;try{return (await fetch(origin+'/',{signal:AbortSignal.timeout(1000)})).ok;}catch{return false;}});
  await verify(children);
 }finally{
  controller.abort();await running;await stopProcesses(children,100);
  for(const child of children)if(child.ownedLock && child.pid && (child.exitCode!==null || child.signalCode!==null))removeOwnedLock(child.ownedLock,child.pid);
  await assertPortFree(settings.port);
  assert.equal(existsSync(join(settings.dataDir,'portal.lock')),false,'portal lock survived cleanup');
  for(const db of [settings.database])assert.equal(existsSync(db+'.collector.lock'),false,'collector lock survived cleanup');
 }
}
let demoWorkspace;
await session(true,async()=>{
 const key=readFileSync(join(settings.dataDir,'registration-key.txt'),'utf8').trim();
 const a=await api('register',{name:'Launcher verification',email:'owner@example.test',password:'verification-password-only-123',registrationKey:key});
 assert.equal(a.desktopMode,'demo');workspace=(await api('workspaces'))[0].id;demoWorkspace=workspace;
 await api('desktop-collector',{});
 await until(async()=>{const list=await api('workspaces');return list.some(w=>w.id===workspace&&w.collectionStatus==='Live collection connected');});
 const r=await fetch(origin+'/api/devices',{headers:{Origin:origin,Cookie:cookie,'X-Sentinel-Workspace':workspace}});assert.equal(r.status,200);
 const reset=await fetch(origin+'/api/network/reset',{method:'POST',headers:{Origin:origin,Cookie:cookie,'X-Sentinel-CSRF':csrf,'X-Sentinel-Workspace':workspace,'Content-Type':'application/json','X-Sentinel-Reset':'network'},body:JSON.stringify({confirmation:'RESET NETWORK'}),signal:AbortSignal.timeout(15000)});
 const cleared=await reset.json();assert.equal(reset.status,200,JSON.stringify(cleared));assert.ok(cleared.resetAt);
 console.log('PASS: real collector process acknowledged network reset and portal synchronization resumed');
 // Logging out must leave the collector process and its synchronization running.
 await api('logout',{});cookie='';csrf='';await sleep(1500);
 await api('login',{email:'owner@example.test',password:'verification-password-only-123'});
 assert.ok((await api('workspaces')).some(w=>w.id===workspace&&w.collectionStatus==='Live collection connected'));
 console.log('PASS: demo launch, first pairing, synchronization and browser sign-out independence');
});
const originalKey=readFileSync(settings.credentialFile,'utf8');
cookie='';csrf='';
await session(true,async()=>{
 const a=await api('login',{email:'owner@example.test',password:'verification-password-only-123'});assert.equal(a.desktopMode,'');
 workspace=demoWorkspace;
 await until(async()=>{const list=await api('workspaces');return list.some(w=>w.id===workspace&&w.collectionStatus==='Live collection connected');});
 assert.equal(readFileSync(settings.credentialFile,'utf8'),originalKey);
 console.log('PASS: restart reconnects without setup or a changed credential');
});
if(process.argv.includes('--live')){
 cookie='';csrf='';
 await session(false,async()=>{
  const a=await api('login',{email:'owner@example.test',password:'verification-password-only-123'});assert.equal(a.desktopMode,'');
  workspace=demoWorkspace;
  const accountWorkspaces=await api('workspaces');assert.equal(accountWorkspaces.filter(w=>w.role==='owner').length,1);
  assert.equal(accountWorkspaces.find(w=>w.role==='owner').id,demoWorkspace);workspace=demoWorkspace;
  await until(async()=>{
   const status=await fetch(origin+'/api/collector/status',{headers:{Origin:origin,Cookie:cookie,'X-Sentinel-Workspace':workspace}}).then(r=>r.json());
   return status.connected && status.demo===false && status.captureHealthy;
  });
  assert.equal(readFileSync(settings.credentialFile,'utf8'),originalKey);
  console.log('PASS: live capture reuses the same owner workspace, collector database and credential');
 });
}
console.log(`PASS: no portal or collector left running. Verification data: ${dir}`);
