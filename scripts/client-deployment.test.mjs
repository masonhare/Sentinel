import test from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,mkdirSync,writeFileSync,readFileSync,rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join,resolve,sep} from 'node:path';
import {clientDeployment,writeClientDeployment,installerDeployment} from './client-deployment.mjs';
function fixture(t){const root=mkdtempSync(join(tmpdir(),'sentinel-deployment-test-'));t.after(()=>{assert.ok(resolve(root).startsWith(resolve(tmpdir())+sep));rmSync(root,{recursive:true,force:true});});return root;}
test('server writes only public connection information for the managed app build',t=>{
 const root=fixture(t);writeClientDeployment(root,'https://clinic.duckdns.org:8443','demo');
 assert.deepEqual(clientDeployment(root),{server:'https://clinic.duckdns.org:8443',mode:'demo'});
 const profile=JSON.parse(readFileSync(join(root,'.sentinel/shared/config/desktop-client.json'),'utf8'));assert.deepEqual(Object.keys(profile).sort(),['mode','server']);
 assert.throws(()=>writeClientDeployment(root,'http://192.168.1.20:8080'),/HTTPS/);
});
test('build uses the existing managed hostname instead of baking in a private IP',t=>{
 const root=fixture(t);const folder=join(root,'.sentinel/shared/config');mkdirSync(folder,{recursive:true});
 writeFileSync(join(folder,'public-https.json'),JSON.stringify({hostname:'clinic.duckdns.org',tokenFile:'PRIVATE-PATH'}));
 writeFileSync(join(folder,'desktop-launch.json'),JSON.stringify({lanPort:9443}));
 assert.deepEqual(clientDeployment(root),{server:'https://clinic.duckdns.org:9443',mode:'live'});
});

test('normal installer stays live even when the most recent server was a demo',t=>{
 const root=fixture(t);writeClientDeployment(root,'https://server.example.test:8443','demo');
 assert.deepEqual(installerDeployment(root),{server:'https://server.example.test:8443',mode:'live'});
 assert.equal(clientDeployment(root).mode,'demo');
});
