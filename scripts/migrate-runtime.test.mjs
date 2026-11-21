import {test} from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,mkdirSync,writeFileSync,readFileSync,existsSync,rmSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {migrateRuntime} from './migrate-runtime.mjs';
const dead=()=>{throw Object.assign(new Error('gone'),{code:'ESRCH'});};
function fixture(){const root=mkdtempSync(join(tmpdir(),'sentinel-layout-'));const put=(name,data)=>{const path=join(root,name);mkdirSync(join(path,'..'),{recursive:true});writeFileSync(path,data);};return {root,put};}
test('migration keeps live/demo data, database sidecars and credentials separate and rewrites config',()=>{
 const {root,put}=fixture();try{
 put('.sentinel-portal/portal.db','real accounts');put('.sentinel/demo/portal/portal.db','demo accounts');put('.sentinel/collector-live.db','live data');put('.sentinel/collector-live.db-wal','live WAL');put('.sentinel/desktop-live-key.txt','private pairing');put('.sentinel/email/sender.json','encrypted sender');put('.sentinel/public-tls/portal.pem','certificate fixture');put('.sentinel/duckdns-token.txt','token fixture');
 put('.sentinel/desktop-launch.json',JSON.stringify({database:'.sentinel/collector-live.db',credentialFile:'.sentinel/desktop-live-key.txt'}));put('.sentinel/public-https.json',JSON.stringify({hostname:'sample.duckdns.org',tokenFile:'duckdns-token.txt'}));put('.sentinel/archive/old.txt','retained capture');put('.sentinel/checks/result.txt','verification');put('baseline-demo.db','old manual demo');
 const moves=migrateRuntime(root,dead);assert.ok(moves.length>0);
 for(const [path,content]of [['live/portal/portal.db','real accounts'],['demo/portal/portal.db','demo accounts'],['live/collector.db','live data'],['live/collector.db-wal','live WAL'],['live/collector-key.txt','private pairing'],['shared/email/sender.json','encrypted sender'],['shared/https/duckdns-token.txt','token fixture'],['shared/archive/old.txt','retained capture'],['shared/checks/result.txt','verification'],['shared/archive/legacy/baseline-demo.db','old manual demo']])assert.equal(readFileSync(join(root,'.sentinel',path),'utf8'),content);
 const cfg=JSON.parse(readFileSync(join(root,'.sentinel/shared/config/desktop-launch.json'),'utf8'));assert.equal(cfg.database,'.sentinel/live/collector.db');assert.equal(cfg.credentialFile,'.sentinel/live/collector-key.txt');
 assert.equal(JSON.parse(readFileSync(join(root,'.sentinel/shared/config/public-https.json'),'utf8')).tokenFile,'../https/duckdns-token.txt');
 assert.ok(existsSync(join(root,'.sentinel/live/README.md')));assert.deepEqual(migrateRuntime(root,dead),[]);
 }finally{rmSync(root,{recursive:true,force:true});}
});
test('migration refuses running or uncertain lock owners and conflicting destinations before moving anything',()=>{
 for(const kind of ['running','denied','conflict']){const {root,put}=fixture();try{put('.sentinel-portal/portal.db','real accounts');if(kind==='conflict')put('.sentinel/live/portal/portal.db','other data');else put('.sentinel-portal/portal.lock','123');assert.throws(()=>migrateRuntime(root,()=>{if(kind==='denied')throw Object.assign(new Error('denied'),{code:'EPERM'});}));assert.equal(readFileSync(join(root,'.sentinel-portal/portal.db'),'utf8'),'real accounts');assert.ok(!existsSync(join(root,'.sentinel/shared/config/layout-version.json')));}finally{rmSync(root,{recursive:true,force:true});}}
});
