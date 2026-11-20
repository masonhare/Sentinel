import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, writeFileSync, existsSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { desktopPlan, removeOwnedLock } from './start-desktop.mjs';

test('both launch modes reuse one owner collection and machine credential',()=>{
 const root=resolve('example'); const live=desktopPlan(root,{});const demo=desktopPlan(root,{demoSeed:true});
 assert.equal(live.url,'http://127.0.0.1:8083');assert.equal(live.url,demo.url);
 assert.equal(live.browserURL,live.url);
 assert.equal(live.dataDir,demo.dataDir);assert.equal(live.database,demo.database);assert.equal(live.credential,demo.credential);
 assert.ok(live.portalArgs.includes('--desktop-credential-file'));assert.ok(demo.portalArgs.includes('--desktop-mode'));
 assert.equal(desktopPlan(root,{database:'explicit.db'}).database,resolve(root,'explicit.db'));
});
test('LAN access requires TLS and configuration can retain existing pairing',()=>{
 assert.throws(()=>desktopPlan('.',{}, {lanAddress:'192.168.4.30:8443'}),/TLS/);
 assert.throws(()=>desktopPlan('.',{}, {port:'8083'}),/integer/);
 const p=desktopPlan('.',{demoSeed:true},{credentialFile:'existing-key.txt',lanAddress:'192.168.4.30:8443',tlsCert:'server.crt',tlsKey:'server.key'});
 assert.equal(p.credential,resolve('existing-key.txt'));assert.ok(p.portalArgs.includes('--lan-listen'));
 assert.equal(p.browserURL,'https://192.168.4.30:8443');
 assert.equal(p.url,'http://127.0.0.1:8083','collector transport remains local');
});
test('cleanup only removes a lock bearing the launched child PID',()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-lock-test-'));const path=join(dir,'portal.lock');
 try{writeFileSync(path,'123\n');removeOwnedLock(path,456);assert.ok(existsSync(path));removeOwnedLock(path,123);assert.equal(existsSync(path),false);removeOwnedLock(path,123);}finally{rmSync(dir,{recursive:true,force:true});}
});
