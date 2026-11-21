import {test} from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,mkdirSync,writeFileSync,rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {publicHTTPS,verifyPrivateDNS} from './public-https.mjs';
import {desktopPlan} from './start-desktop.mjs';
test('owned hostname changes browser URL without changing the private listener',()=>{
 const p=desktopPlan('.',{}, {hostname:'sent1nel.duckdns.org',lanAddress:'192.168.4.25:8443',tlsCert:'portal.pem',tlsKey:'portal.pem'});
 assert.equal(p.browserURL,'https://sent1nel.duckdns.org:8443');assert.equal(p.portalArgs[p.portalArgs.indexOf('--lan-listen')+1],'192.168.4.25:8443');assert.ok(p.portalArgs.includes('--portal-hostname'));assert.ok(!p.portalArgs.includes('0.0.0.0'));
});
test('configuration keeps provider token in a file and never accepts an arbitrary domain',()=>{
 const root=mkdtempSync(join(tmpdir(),'sentinel-public-https-'));
 try{assert.equal(publicHTTPS(root),undefined);mkdirSync(join(root,'.sentinel','shared','config'),{recursive:true});
 const path=join(root,'.sentinel','shared','config','public-https.json');writeFileSync(path,JSON.stringify({hostname:'sent1nel.duckdns.org',tokenFile:'../https/duckdns-token.txt',acceptACMETerms:true}));
 const config=publicHTTPS(root);assert.equal(config.hostname,'sent1nel.duckdns.org');assert.equal(config.tokenFile,join(root,'.sentinel','shared','https','duckdns-token.txt'));
 writeFileSync(path,JSON.stringify({hostname:'attacker.example.com',tokenFile:'token'}));assert.throws(()=>publicHTTPS(root),/registered DuckDNS/);
 }finally{rmSync(root,{recursive:true,force:true})}
});
test('DNS validation requires the current private host address',async()=>{
 await verifyPrivateDNS('sent1nel.duckdns.org','192.168.4.25',async()=>[{address:'192.168.4.25'}]);
});

test('DNS verification refuses public addresses, stale private addresses and IPv6 escapes',async()=>{
 for(const address of ['23.1.2.3','192.168.4.30','2001:4860:4860::8888']){
  await assert.rejects(verifyPrivateDNS('unit.duckdns.org','192.168.4.25',async()=>[{address}],{attempts:1}),/does not resolve/);
 }
 const controller=new AbortController();controller.abort();
 await assert.rejects(verifyPrivateDNS('unit.duckdns.org','192.168.4.25',async()=>{throw new Error('must not resolve after abort')},{signal:controller.signal}));
});
