import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:net';
import http from 'node:http';
import { once } from 'node:events';
import { parseOptions, assertPortFree, assertLANPortFree, startProcess, stopProcesses, waitForHTTP, abortable } from './start-dev.mjs';
test('options accept short startup and explicit overrides', () => {
  assert.deepEqual(parseOptions([]), { open: true, check: false });
  assert.equal(parseOptions(['--database', 'C:\\My Demo\\live.db', '--interface', '5', '--no-open']).database, 'C:\\My Demo\\live.db');
  assert.throws(() => parseOptions(['--database']));
  assert.throws(() => parseOptions(['--unknown']));
  assert.throws(() => parseOptions(['--router']));
  assert.throws(() => parseOptions(['--reset-demo']));
  assert.throws(() => parseOptions(['--clinic', '--reset-demo']));
  assert.equal(parseOptions(['--demo-seed', '--reset-demo']).resetDemo, true);

});

test('occupied ports fail without taking over an existing service', async () => {
  const server = createServer(); server.listen(0); await once(server, 'listening');
  try { await assert.rejects(assertPortFree(server.address().port), /already in use/); assert.equal(server.listening, true); }
  finally { await new Promise(resolve => server.close(resolve)); }
});

test('LAN preflight binds locally, releases the probe, and preserves occupied listeners', async () => {
  const server = createServer(); server.listen(0, '127.0.0.1'); await once(server, 'listening');
  const port = server.address().port;
  await assert.rejects(assertLANPortFree('127.0.0.1', port), /already in use/);
  assert.equal(server.listening, true);
  await new Promise(resolve => server.close(resolve));
  await assertLANPortFree('127.0.0.1', port);
  await assertLANPortFree('127.0.0.1', port);
});

test('IPv6-only localhost listeners are detected before capture starts', async () => {
  const server = createServer(); server.listen({ host: '::1', port: 0 }); await once(server, 'listening');
  try { await assert.rejects(assertPortFree(server.address().port), /already in use/); }
  finally { await new Promise(resolve => server.close(resolve)); }
});

test('readiness waits for HTTP health and handles canceled startup', async () => {
  const server = http.createServer((req, res) => { res.writeHead(200); res.end('ready'); });
  server.listen(0); await once(server, 'listening');
  const url = `http://localhost:${server.address().port}/`;
  try {
    await waitForHTTP(url, [], new AbortController().signal, 2000);
    const canceled = new AbortController(); canceled.abort();
    await assert.rejects(waitForHTTP(url, [], canceled.signal));
    await assert.rejects(waitForHTTP(url, [{ exitCode: 1, signalCode: null }], new AbortController().signal), /exited/);
  } finally { await new Promise(resolve => server.close(resolve)); }
});

test('abort stops waiting even when a service has not exited', async () => {
  const canceled = new AbortController();
  const wait = abortable(new Promise(() => {}), canceled.signal);
  canceled.abort(new Error('stop requested'));
  await assert.rejects(wait, /stop requested/);
});

test('cleanup terminates only owned child processes', async () => {
  const owned = [], unrelated = [];
  const child = startProcess(process.execPath, ['-e', 'setInterval(()=>{},1000)'], { stdio: 'ignore' }, owned);
  const other = startProcess(process.execPath, ['-e', 'setInterval(()=>{},1000)'], { stdio: 'ignore' }, unrelated);
  try {
    await Promise.all([once(child, 'spawn'), once(other, 'spawn')]);
    await stopProcesses(owned, 0);
    const result = await child.result;
    assert.equal(Boolean(result.error), false);
    assert.equal(other.exitCode, null);
    assert.equal(other.signalCode, null);
  } finally { await stopProcesses(unrelated, 0); }
});


test('demo mode cannot reuse a live database or accept capture options', async () => {
 const {parseOptions,demoEnvironment}=await import('./start-dev.mjs');
 assert.equal(parseOptions(['--demo-seed','--no-open']).demoSeed,true);
 for(const arg of ['--database','--interface','--dumpcap']) assert.throws(()=>parseOptions(['--demo-seed',arg,'anything']));
 const env=demoEnvironment({PATH:'tools',SENTINEL_DATABASE_PATH:'live.db',SENTINEL_LLM_API_KEY:'secret',SENTINEL_ALERT_WEBHOOK_URL:'https://example.test'},'web');
 assert.equal(env.SENTINEL_DATABASE_PATH,undefined);assert.equal(env.SENTINEL_LLM_API_KEY,'secret');assert.equal(env.SENTINEL_ALERT_WEBHOOK_URL,undefined);
 assert.equal(env.GOPROXY,'off');assert.equal(env.SENTINEL_STATIC_DIR,'web');
});


test('demo readiness checks browser-origin module requests and rejects broken assets', async () => {
 const {verifyDemoWebsite}=await import('./start-dev.mjs');
 let blocked=true,wrongType=false;
 const seen=[];
 const server=http.createServer((req,res)=>{
  seen.push(req.headers.origin);
  if(blocked){res.writeHead(403);res.end('origin not allowed');return;}
  if(req.url==='/'){res.setHeader('Content-Type','text/html');res.end('<html><script type="module" src="/assets/app.js"></script><link href="/assets/app.css" rel="stylesheet"></html>');}
  else if(req.url.endsWith('.js')){res.setHeader('Content-Type',wrongType?'text/html':'text/javascript');res.end('console.log("demo")');}
  else {res.setHeader('Content-Type','text/css');res.end('body{color:white}');}
 });
 server.listen(0,'127.0.0.1');await once(server,'listening');
 const base=`http://127.0.0.1:${server.address().port}/`;const signal=new AbortController().signal;
 try{
  await assert.rejects(verifyDemoWebsite(base,signal),/403/);
  blocked=false;await verifyDemoWebsite(base,signal);
  wrongType=true;await assert.rejects(verifyDemoWebsite(base,signal),/wrong content type/);
  assert.ok(seen.every(origin=>origin===new URL(base).origin));
 }finally{await new Promise(resolve=>server.close(resolve));}
});
