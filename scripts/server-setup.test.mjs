import test from 'node:test';
import assert from 'node:assert/strict';
import {mkdtempSync,readFileSync,writeFileSync,mkdirSync,existsSync} from 'node:fs';
import {join} from 'node:path';
import {tmpdir} from 'node:os';
import {saveAI,saveHTTPS,loadAIEnvironment,serverReadiness,startSetupServer} from './server-setup.mjs';
const root=()=>mkdtempSync(join(tmpdir(),'sentinel-server-setup-'));
const ai={endpoint:'https://provider.example/v1/chat/completions',model:'test-model',apiKey:'fake-private-provider-key'};
test('key-only Gemini setup fills provider details and key rotation preserves an existing provider',()=>{
 const dir=root();saveAI(dir,{apiKey:'fake-gemini-key'});let env=loadAIEnvironment(dir,{});
 assert.equal(env.SENTINEL_LLM_MODEL,'gemini-3.5-flash-lite');assert.equal(env.SENTINEL_LLM_ENDPOINT,'https://generativelanguage.googleapis.com/v1beta/openai/chat/completions');assert.equal(serverReadiness(dir,{}).ai,true);
 saveAI(dir,ai);saveAI(dir,{apiKey:'rotated-key'});env=loadAIEnvironment(dir,{});assert.equal(env.SENTINEL_LLM_ENDPOINT,ai.endpoint);assert.equal(env.SENTINEL_LLM_MODEL,ai.model);assert.equal(env.SENTINEL_LLM_API_KEY,'rotated-key');
});
test('fresh install needs setup; encrypted AI settings load only into server environment',()=>{
 const dir=root();assert.equal(serverReadiness(dir,{}).ready,false);saveAI(dir,ai);
 const saved=readFileSync(join(dir,'.sentinel/shared/server/ai.json'),'utf8');assert.ok(!saved.includes(ai.apiKey));
 assert.equal(loadAIEnvironment(dir,{}).SENTINEL_LLM_API_KEY,ai.apiKey);const status=serverReadiness(dir,{});assert.equal(status.ai,true);assert.ok(!JSON.stringify(status).includes(ai.apiKey));
 assert.throws(()=>saveAI(dir,{...ai,endpoint:'http://provider.example/chat'}),/HTTPS/);
 assert.equal(loadAIEnvironment(dir,{SENTINEL_LLM_API_KEY:'environment-key'}).SENTINEL_LLM_API_KEY,'environment-key');
});
test('legacy configured Gmail sender reports its actual default address without revealing the password',()=>{
 const dir=root(),email=join(dir,'.sentinel/shared/email');mkdirSync(email,{recursive:true});
 writeFileSync(join(email,'sender.json'),JSON.stringify({secret:'legacy-encrypted-password'}));writeFileSync(join(email,'sender.key'),'existing-key');
 const state=serverReadiness(dir,{});assert.equal(state.email,true);assert.equal(state.sender,'sentinelnet.noreply@gmail.com');assert.ok(!JSON.stringify(state).includes('legacy-encrypted-password'));
});
test('HTTPS requires owned hostname, private token and explicit agreement; token is never returned',()=>{
 const dir=root();assert.throws(()=>saveHTTPS(dir,{hostname:'example.com',acceptTerms:true,token:'a'.repeat(32)}),/DuckDNS/);
 assert.throws(()=>saveHTTPS(dir,{hostname:'test.duckdns.org',token:'a'.repeat(32)}),/Agreement/);
 saveHTTPS(dir,{hostname:'test.duckdns.org',acceptTerms:true,token:'a'.repeat(32)});
 const status=serverReadiness(dir,{});assert.equal(status.https,true);assert.ok(!JSON.stringify(status).includes('a'.repeat(32)));
 saveHTTPS(dir,{hostname:'test.duckdns.org',acceptTerms:true});assert.equal(serverReadiness(dir,{}).https,true);
 assert.ok(!existsSync(join(dir,'desktop/resources/deployment.json')));
});
test('operator setup is loopback-only, authenticated, origin checked, and cannot finish incomplete',async()=>{
 const dir=root();let emails=0;
 const setup=await startSetupServer(dir,{env:{},emailWriter:async(root,input)=>{emails++;assert.equal(input.password,'fake-password');const directory=join(root,'.sentinel/shared/email');mkdirSync(directory,{recursive:true});writeFileSync(join(directory,'sender.json'),JSON.stringify({address:'operator@gmail.com',secret:'encrypted-test-value'}));writeFileSync(join(directory,'sender.key'),'test-key');}});
 setup.done.catch(()=>{});const url=new URL(setup.url),token=url.hash.slice(1);url.hash='';const headers={'X-Sentinel-Setup':token,Origin:url.origin,'Content-Type':'application/json'};
 try{
  assert.equal(url.hostname,'127.0.0.1');assert.equal((await fetch(url.origin+'/status')).status,403);
  assert.equal((await fetch(url.origin+'/status',{headers:{...headers,Origin:'https://attacker.example'}})).status,403);
  assert.equal((await fetch(url.origin+'/finish',{method:'POST',headers,body:'{}'})).status,400);
  const html=await(await fetch(url)).text();assert.ok(!html.includes(token));assert.ok(html.includes('SERVER'));
  assert.equal((await fetch(url.origin+'/ai',{method:'POST',headers,body:JSON.stringify(ai)})).status,200);
  assert.equal((await fetch(url.origin+'/email',{method:'POST',headers,body:JSON.stringify({address:'operator@gmail.com',password:'fake-password'})})).status,200);
  assert.equal(emails,1);
  assert.equal((await fetch(url.origin+'/https',{method:'POST',headers,body:JSON.stringify({hostname:'test.duckdns.org',token:'a'.repeat(32),acceptTerms:true})})).status,200);
  const status=await(await fetch(url.origin+'/status',{headers})).json();assert.equal(status.ready,true);assert.ok(!JSON.stringify(status).includes(ai.apiKey));
  assert.equal((await fetch(url.origin+'/finish',{method:'POST',headers,body:'{}'})).status,200);await setup.done;
 }finally{setup.close();}
});
