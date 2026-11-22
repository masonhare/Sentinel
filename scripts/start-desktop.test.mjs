import * as fs from 'node:fs';
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, existsSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { desktopPlan, removeOwnedLock, resetDemoStorage, recoverStoppedLock } from './start-desktop.mjs';
test('shared server has no automatic local pairing and uses the same HTTPS frontend/API',()=>{
 const plan=desktopPlan('.', {serverOnly:true}, {lanAddress:'192.168.1.20:8443',tlsCert:'cert.pem',tlsKey:'cert.pem',hostname:'example.duckdns.org'});
 assert.equal(plan.browserURL,'https://example.duckdns.org:8443');
 assert.equal(plan.portalArgs.includes('--desktop-credential-file'),false);
 assert.ok(plan.portalArgs.includes('--lan-listen'));
 assert.ok(plan.portalArgs.includes('--email-sender-dir'));
});

test('demo isolates accounts, collection and credentials from all real-mode overrides',()=>{
 const root=resolve('example'); const live=desktopPlan(root,{});const demo=desktopPlan(root,{demoSeed:true});
 assert.equal(live.url,'http://127.0.0.1:8083');assert.equal(live.url,demo.url);
 assert.equal(live.browserURL,live.url);
 assert.equal(live.dataDir,join(root,'.sentinel','live','portal'));assert.equal(live.database,join(root,'.sentinel','live','collector.db'));assert.equal(live.credential,join(root,'.sentinel','live','collector-key.txt'));
 assert.notEqual(live.dataDir,demo.dataDir);assert.notEqual(live.database,demo.database);assert.notEqual(live.credential,demo.credential);
 assert.ok(demo.portalArgs.includes("--demo-accounts"));
 const custom=desktopPlan(root,{demoSeed:true},{dataDir:"real-portal",database:"real.db",credentialFile:"real-key.txt"});
 assert.equal(custom.database,demo.database);assert.equal(custom.dataDir,demo.dataDir);assert.equal(custom.credential,demo.credential);
 assert.ok(live.portalArgs.includes('--desktop-credential-file'));assert.ok(demo.portalArgs.includes('--desktop-mode'));
 assert.equal(desktopPlan(root,{database:'explicit.db'}).database,resolve(root,'explicit.db'));
});
test('LAN access requires TLS and configuration can retain existing pairing',()=>{
 assert.throws(()=>desktopPlan('.',{}, {lanAddress:'192.168.4.30:8443'}),/TLS/);
 assert.throws(()=>desktopPlan('.',{}, {port:'8083'}),/integer/);
 const p=desktopPlan('.',{},{credentialFile:'existing-key.txt',lanAddress:'192.168.4.30:8443',tlsCert:'server.crt',tlsKey:'server.key'});
 assert.equal(p.credential,resolve('existing-key.txt'));assert.ok(p.portalArgs.includes('--lan-listen'));
 assert.equal(p.browserURL,'https://192.168.4.30:8443');
 assert.equal(p.url,'http://127.0.0.1:8083','collector transport remains local');
});
test('cleanup only removes a lock bearing the launched child PID',()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-lock-test-'));const path=join(dir,'portal.lock');
 try{writeFileSync(path,'123\n');removeOwnedLock(path,456);assert.ok(existsSync(path));removeOwnedLock(path,123);assert.equal(existsSync(path),false);removeOwnedLock(path,123);}finally{rmSync(dir,{recursive:true,force:true});}
});

test('whole-demo reset archives only isolated state and refuses locked data',()=>{
 const root=mkdtempSync(join(tmpdir(),'sentinel-demo-reset-'));
 try {
  const dir=resolve(root,'.sentinel','demo');
  const { mkdirSync } = fs;
  mkdirSync(join(dir,'portal'),{recursive:true});writeFileSync(join(root,'real.db'),'real data');
  writeFileSync(join(dir,'portal','portal.lock'),'1');
  assert.throws(()=>resetDemoStorage(root),/locked/);assert.ok(existsSync(dir));
  fs.unlinkSync(join(dir,'portal','portal.lock'));writeFileSync(join(dir,'collector.db'),'demo data');
  const archived=resetDemoStorage(root);assert.equal(existsSync(dir),false);assert.ok(existsSync(join(archived,'collector.db')));
  assert.equal(fs.readFileSync(join(root,'real.db'),'utf8'),'real data');
  assert.throws(()=>resetDemoStorage(root,resolve(root,'..')),/inside/);
 }finally{rmSync(root,{recursive:true,force:true});}
});


test('restart recovers only a confirmed dead process marker and preserves all data',()=>{
 const root=mkdtempSync(join(tmpdir(),'sentinel-stale-lock-'));
 const path=join(root,'portal.lock'), db=join(root,'portal.db');
 try {
  writeFileSync(db,'saved account data');writeFileSync(path,'123\n');
  const dead=()=>{throw Object.assign(new Error('gone'),{code:'ESRCH'});};
  assert.equal(recoverStoppedLock(path,dead),true);assert.equal(existsSync(path),false);
  assert.equal(fs.readFileSync(db,'utf8'),'saved account data');
  assert.equal(recoverStoppedLock(path,dead),false);
  writeFileSync(path,'123\n');assert.equal(recoverStoppedLock(path,()=>{}),false);assert.ok(existsSync(path));
  assert.equal(recoverStoppedLock(path,()=>{throw Object.assign(new Error('denied'),{code:'EPERM'});}),false);assert.ok(existsSync(path));
  assert.equal(recoverStoppedLock(path,()=>{writeFileSync(path,'456\n');dead();}),false);assert.equal(fs.readFileSync(path,'utf8'),'456\n');
  writeFileSync(path,'not a PID');assert.equal(recoverStoppedLock(path,dead),false);assert.ok(existsSync(path));
 }finally{rmSync(root,{recursive:true,force:true});}
});
