import {createRun} from './runtime-paths.mjs';
// Real portal + collector process verification, isolated from the user's data.
// node scripts/verify-desktop.mjs [--live] (--live needs a capture-capable host).
import assert from 'node:assert/strict';
import https from 'node:https';
import {X509Certificate} from 'node:crypto';
import {publicHTTPS} from './public-https.mjs';
import { mkdirSync, writeFileSync, readFileSync, existsSync } from 'node:fs';
import { resolve, join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { launchDesktop, removeOwnedLock, desktopPlan } from './start-desktop.mjs';
import { stopProcesses, assertPortFree } from './start-dev.mjs';
const root=resolve(import.meta.dirname,'..');
const dir=createRun(root,'checks','desktop-verification');mkdirSync(dir,{recursive:true});
const settings={lanSharing:process.argv.includes("--lan"),lanPort:18443,demoRoot:join(dir,'demo'),port:18083,dataDir:join(dir,'portal'),binDir:join(dir,'bin'),database:join(dir,'collection.db'),credentialFile:join(dir,'collector-key.txt')};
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
 const plan=desktopPlan(root,{demoSeed:demo},settings);
 const running=launchDesktop(root,{demoSeed:demo,open:false,check:false},children,controller.signal).catch(e=>{if(!controller.signal.aborted)failure=e;});
 try{
  await until(async()=>{if(failure)throw failure;try{return (await fetch(origin+'/',{signal:AbortSignal.timeout(1000)})).ok;}catch{return false;}});
  await verify(children);
 }finally{
  controller.abort();await running;await stopProcesses(children,100);
  for(const child of children)if(child.ownedLock && child.pid && (child.exitCode!==null || child.signalCode!==null))removeOwnedLock(child.ownedLock,child.pid);
  await assertPortFree(settings.port);
  assert.equal(existsSync(join(plan.dataDir,'portal.lock')),false,'portal lock survived cleanup');
  for(const db of [plan.database])assert.equal(existsSync(db+'.collector.lock'),false,'collector lock survived cleanup');
 }
}
let demoWorkspace;
const demoPlan=desktopPlan(root,{demoSeed:true},settings);
let demoAccounts;
const demoLogin=async(index=0)=>api('login',{email:demoAccounts[index].email,password:demoAccounts[index].password});
async function network(path){
 const r=await fetch(origin+path,{headers:{Origin:origin,Cookie:cookie,'X-Sentinel-Workspace':workspace},signal:AbortSignal.timeout(8000)});
 assert.equal(r.status,200);return r.json();
}

await session(true,async()=>{
 if(settings.lanSharing){
  const trusted=publicHTTPS(root);
  const tlsDir=join(root,'.sentinel','shared','https','local');
  const cert=trusted?undefined:new X509Certificate(readFileSync(join(tlsDir,'server.crt')));
  const address=trusted?.hostname || cert.subjectAltName.match(/IP Address:((?:10|172|192)\.[0-9.]+)/)?.[1];assert.ok(address);
  const options=trusted?{}:{ca:readFileSync(join(tlsDir,'sentinel-lan-ca.crt'))};
  await new Promise((resolve,reject)=>{const req=https.get(`https://${address}:${settings.lanPort}/`,{...options,timeout:8000},response=>{try{assert.equal(response.statusCode,200);assert.equal(response.socket.authorized,true);response.resume();response.on('end',resolve);}catch(e){reject(e)}});req.on('error',reject);req.on('timeout',()=>req.destroy(new Error('LAN HTTPS check timed out')));});
  console.log(trusted?'PASS: hostname HTTPS verifies through standard public trust without a local CA':'PASS: automatically detected LAN HTTPS responds with verified certificate identity and trust');
 }

 demoAccounts=JSON.parse(readFileSync(join(demoPlan.dataDir,'demo-accounts.json'),'utf8'));
 const a=await demoLogin();assert.equal(a.user.name,'John Manager');
 const clinic=(await api('workspaces')).find(w=>w.role==='owner');assert.equal(clinic.name,'Clinic');workspace=clinic.id;demoWorkspace=workspace;
 const email=await network('/api/email/settings');assert.equal(email.config.from,'sentinelnet.noreply@gmail.com');assert.equal(email.senderManaged,true);assert.equal(email.config.replyTo,'');assert.deepEqual(email.config.audits||[],[]);assert.equal(email.passwordSet,false);assert.equal(email.config.immediate,false);
 const manager={cookie,csrf};
 cookie='';csrf='';await demoLogin(1);assert.equal((await api('workspaces')).length,1,'technician was pre-invited');
 ({cookie,csrf}=manager);workspace=demoWorkspace;
 const invitation=await api('invite',{email:'tech@clinic.test'});
 const managerAgain={cookie,csrf};cookie='';csrf='';await demoLogin(1);
 await api('accept',{token:invitation.token});
 const memberships=await api('workspaces');assert.equal(memberships.length,2);assert.ok(memberships.some(w=>w.id===demoWorkspace && w.role==='investigator'));
 const technician={cookie,csrf};({cookie,csrf}=managerAgain);
 await until(async()=>{const devices=await network('/api/devices');return devices.some(d=>d.name==='Reception-IPP-Printer');},30000);
 const ownerDevices=await network('/api/devices');({cookie,csrf}=technician);
 const techDevices=await network('/api/devices');assert.ok(ownerDevices.every(d=>techDevices.some(t=>t.deviceId===d.deviceId)));
 assert.ok(JSON.stringify(techDevices).includes('Reception-IPP-Printer'));
 ({cookie,csrf}=managerAgain);
 console.log('PASS: seeded accounts, isolated email preferences, managed sender, invitation acceptance and shared clinic inventory');
 await until(async()=>{const list=await api('workspaces');return list.some(w=>w.id===workspace&&w.collectionStatus==='Live collection connected');});
 const r=await fetch(origin+'/api/devices',{headers:{Origin:origin,Cookie:cookie,'X-Sentinel-Workspace':workspace}});assert.equal(r.status,200);
 const reset=await fetch(origin+'/api/network/reset',{method:'POST',headers:{Origin:origin,Cookie:cookie,'X-Sentinel-CSRF':csrf,'X-Sentinel-Workspace':workspace,'Content-Type':'application/json','X-Sentinel-Reset':'network'},body:JSON.stringify({confirmation:'RESET NETWORK'}),signal:AbortSignal.timeout(15000)});
 const cleared=await reset.json();assert.equal(reset.status,200,JSON.stringify(cleared));assert.ok(cleared.resetAt);
 console.log('PASS: real collector process acknowledged network reset and portal synchronization resumed');
 // Logging out must leave the collector process and its synchronization running.
 await api('logout',{});cookie='';csrf='';await sleep(1500);
 await demoLogin();
 assert.ok((await api('workspaces')).some(w=>w.id===workspace&&w.collectionStatus==='Live collection connected'));
 console.log('PASS: demo launch, first pairing, synchronization and browser sign-out independence');
});
const originalKey=readFileSync(demoPlan.credential,'utf8');
cookie='';csrf='';
await session(true,async()=>{
 const a=await demoLogin();assert.equal(a.desktopMode,'');
 workspace=demoWorkspace;assert.equal((await api('workspaces')).find(w=>w.id===workspace).name,'Clinic');
 await until(async()=>{const list=await api('workspaces');return list.some(w=>w.id===workspace&&w.collectionStatus==='Live collection connected');});
 assert.equal(readFileSync(demoPlan.credential,'utf8'),originalKey);
 console.log('PASS: restart reconnects without setup or a changed credential');
});
if(process.argv.includes('--live')){
 cookie='';csrf='';
 await session(false,async()=>{
  await api('register',{name:'Live verification',email:'owner@example.test',password:'verification-password-only-123'});
  const accountWorkspaces=await api('workspaces');assert.equal(accountWorkspaces.filter(w=>w.role==='owner').length,1);
  workspace=accountWorkspaces.find(w=>w.role==='owner').id;assert.notEqual(workspace,demoWorkspace);
  await api('desktop-collector',{});
  await until(async()=>{
   const status=await fetch(origin+'/api/collector/status',{headers:{Origin:origin,Cookie:cookie,'X-Sentinel-Workspace':workspace}}).then(r=>r.json());
   return status.connected && status.demo===false && status.captureHealthy;
  });
  assert.notEqual(readFileSync(settings.credentialFile,'utf8'),originalKey);
  assert.equal(readFileSync(demoPlan.credential,'utf8'),originalKey);
  console.log('PASS: live capture uses independent accounts, workspace, database and credential');
 });
}
console.log(`PASS: no portal or collector left running. Verification data: ${dir}`);
