import test from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:net';
import http from 'node:http';
import { once } from 'node:events';
import { parseOptions, backendEnvironment, liveDatabase, assertPortFree, startProcess, stopProcesses, waitForHTTP, abortable, captureHeartbeat } from './start-dev.mjs';
import { resolve } from 'node:path';
test('options accept short startup and explicit overrides', () => {
  assert.deepEqual(parseOptions([]), { open: true, check: false });
  assert.equal(parseOptions(['--database', 'C:\\My Demo\\live.db', '--interface', '5', '--no-open']).database, 'C:\\My Demo\\live.db');
  assert.throws(() => parseOptions(['--database']));
  assert.throws(() => parseOptions(['--unknown']));
  assert.throws(() => parseOptions(['--router']));

});

test('backend settings select real streaming without changing parent environment', () => {
  const original = { SENTINEL_FIXTURE: 'volume-spike', SENTINEL_NETFLOW_LISTEN_ADDR: ':2055', SENTINEL_ALERT_WEBHOOK_URL: 'test', SENTINEL_LLM_API_KEY: 'local-test-key' };
  const env = backendEnvironment(original, 'chosen.db', 'live.pcap');
  assert.equal(env.SENTINEL_COLLECTOR_SOURCE, 'pcap');
  assert.equal(env.SENTINEL_DATABASE_PATH, 'chosen.db');
  assert.equal(env.SENTINEL_PCAP_STREAM, 'true');
  assert.equal(env.SENTINEL_ANALYSIS_INTERVAL, '10s');
  assert.equal(env.SENTINEL_LLM_API_KEY, original.SENTINEL_LLM_API_KEY);
  assert.equal(env.SENTINEL_NETFLOW_LISTEN_ADDR, undefined);
  assert.equal(env.SENTINEL_ALERT_WEBHOOK_URL, undefined);
  assert.equal(original.SENTINEL_FIXTURE, 'volume-spike');
  assert.equal(backendEnvironment({ SENTINEL_DISCOVERY_INTERFACE_INDEX: '999' }, 'chosen.db', 'live.pcap', 'token', 7).SENTINEL_DISCOVERY_INTERFACE_INDEX, '7');
});

test('live database is isolated from demo files and stale terminal settings', () => {
  const root = resolve('example-project');
  const database = liveDatabase(root);
  assert.equal(database, resolve(root, '.sentinel/live.db'));
  const env = backendEnvironment({ SENTINEL_DATABASE_PATH: 'baseline-demo.db', SENTINEL_DB_PATH: 'sentinel.db' }, database, 'new-live.pcap');
  assert.equal(env.SENTINEL_DATABASE_PATH, database);
  assert.equal(liveDatabase(root, 'chosen-live.db'), resolve(root, 'chosen-live.db'));
});

test('capture coverage uses a fresh private token and a bounded heartbeat request', async () => {
  const env = backendEnvironment({ SENTINEL_CAPTURE_TOKEN: 'stale-token' }, 'live.db', 'capture.pcap', 'private-test-token');
  assert.equal(env.SENTINEL_CAPTURE_TOKEN, 'private-test-token');
  let received;
  const server = http.createServer((req, res) => {
    let raw = ''; req.on('data', data => { raw += data; }); req.on('end', () => {
      received = { token: req.headers['x-sentinel-capture'], body: JSON.parse(raw) };
      res.writeHead(200, { 'Content-Type': 'application/json' }); res.end('{"ok":true}');
    });
  });
  server.listen(0); await once(server, 'listening');
  try {
    await captureHeartbeat(`http://localhost:${server.address().port}/`, env.SENTINEL_CAPTURE_TOKEN, 'capture-run', new AbortController().signal);
    assert.deepEqual(received, { token: 'private-test-token', body: { runId: 'capture-run' } });
  } finally { await new Promise(resolve => server.close(resolve)); }
});

test('capture heartbeat includes API authentication when configured', async () => {
  let headers;
  const server=http.createServer((req,res)=>{headers=req.headers;req.resume();res.writeHead(200);res.end('{}');});
  server.listen(0,'127.0.0.1');await once(server,'listening');
  try {
    await captureHeartbeat(`http://127.0.0.1:${server.address().port}/`,'capture-token','run',new AbortController().signal,'api-token');
    assert.equal(headers.authorization,'Bearer api-token');
    assert.equal(headers['x-sentinel-capture'],'capture-token');
  } finally {await new Promise(resolve=>server.close(resolve));}
});

test('occupied ports fail without taking over an existing service', async () => {
  const server = createServer(); server.listen(0); await once(server, 'listening');
  try { await assert.rejects(assertPortFree(server.address().port), /already in use/); assert.equal(server.listening, true); }
  finally { await new Promise(resolve => server.close(resolve)); }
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
