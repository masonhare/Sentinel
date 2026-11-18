// Windows development launcher. Capture metadata and secrets stay local.
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, openSync, closeSync, statSync } from 'node:fs';
import { dirname, resolve, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createConnection } from 'node:net';
import http from 'node:http';
import { randomUUID } from 'node:crypto';
import { setTimeout as sleep } from 'node:timers/promises';

export function parseOptions(args) {
  const options = { open: true, check: false };
  for (let i = 0; i < args.length; i++) {
    const key = args[i];
    if (key === '--demo-seed') options.demoSeed = true;
    else if (key === '--clinic') { options.demoSeed = true; options.clinic = true; }
    else if (key === '--no-open') options.open = false;
    else if (key === '--check') options.check = true;
    else if (key === '--help') options.help = true;
    else if (['--database', '--interface', '--dumpcap'].includes(key)) {
      if (!args[i + 1] || args[i + 1].startsWith('--')) throw new Error(`Missing value for ${key}`);
      options[key.slice(2)] = args[++i];
    } else throw new Error(`Unknown option: ${key}`);
  }
  if(options.demoSeed && (options.database || options.interface || options.dumpcap)) throw new Error('--demo-seed always uses a fresh database and no capture options');
  return options;
}

export function backendEnvironment(original, database, capture, captureToken, discoveryIndex) {
  const env = { ...original };
  for (const key of ['SENTINEL_FIXTURE_SCENARIO', 'SENTINEL_FIXTURE', 'SENTINEL_FLOW_PATH', 'SENTINEL_FLOW_LOG_PATH', 'SENTINEL_NETFLOW_LISTEN_ADDR', 'SENTINEL_NETFLOW_EXPORTER_IP', 'SENTINEL_NETWORK_INFO', 'SENTINEL_NETWORK_SETTINGS_PATH']) delete env[key];
  Object.assign(env, {
    SENTINEL_DATABASE_PATH: database, SENTINEL_COLLECTOR_SOURCE: 'pcap',
    SENTINEL_PCAP_PATH: capture, SENTINEL_PCAP_STREAM: 'true',
    SENTINEL_STREAM_FLUSH_INTERVAL: '5s', SENTINEL_ANALYSIS_INTERVAL: '10s',
    SENTINEL_PORT: '8080',
  });
  delete env.SENTINEL_CAPTURE_TOKEN;
  if (captureToken) env.SENTINEL_CAPTURE_TOKEN = captureToken;
  delete env.SENTINEL_DISCOVERY_INTERFACE_INDEX;
  if (discoveryIndex) env.SENTINEL_DISCOVERY_INTERFACE_INDEX = String(discoveryIndex);
  return env;
}

export async function captureHeartbeat(url, token, runID, signal, apiToken = '') {
  const response = await fetch(url, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Sentinel-Capture': token, ...(apiToken ? { Authorization: `Bearer ${apiToken}` } : {}) },
    body: JSON.stringify({ runId: runID }),
    signal: AbortSignal.any([signal, AbortSignal.timeout(2000)]),
  });
  await response.arrayBuffer();
  if (!response.ok) throw new Error('Capture coverage heartbeat was rejected.');
}

export function liveDatabase(root, override) {
  // Live mode never inherits a demo database from an older terminal session.
  // Only an explicit launcher argument can change its dedicated database.
  return resolve(root, override || '.sentinel/live.db');
}

export function assertPortFree(port) {
  // Windows can allow a wildcard bind alongside an existing loopback listener.
  // Probe both loopback families so an old Vite cannot masquerade as ours.
  return Promise.all(['127.0.0.1', '::1'].map(host => new Promise((resolve, reject) => {
    const socket = createConnection({ host, port });
    const finish = error => { socket.destroy(); if (error) reject(error); else resolve(); };
    socket.once('connect', () => finish(new Error(`Port ${port} is already in use. Stop the previous backend/frontend, then run start.cmd again. No existing process was stopped.`)));
    socket.once('error', error => {
      if (['ECONNREFUSED', 'EAFNOSUPPORT', 'ENETUNREACH', 'EADDRNOTAVAIL'].includes(error.code)) finish();
      else finish(new Error(`Cannot check port ${port}: ${error.code}`));
    });
    socket.setTimeout(1500, () => finish(new Error(`Cannot verify port ${port}; its connection check timed out.`)));
  })));
}

export function startProcess(command, args, options, children) {
  const child = spawn(command, args, { windowsHide: true, ...options });
  child.result = new Promise(resolve => {
    child.once('error', error => { child.launchError = error; resolve({ error, code: null }); });
    child.once('exit', (code, signal) => resolve({ code, signal }));
  });
  children.push(child);
  return child;
}

export function abortable(promise, signal) {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    const abort = () => reject(signal.reason);
    signal.addEventListener('abort', abort, { once: true });
    promise.then(value => { signal.removeEventListener('abort', abort); resolve(value); }, error => { signal.removeEventListener('abort', abort); reject(error); });
  });
}

// Only processes started by this invocation are stopped. Graceful console
// Ctrl+C is allowed first; Windows tree termination is the fallback.
export async function stopProcesses(children, graceMs = 3000) {
  const alive = children.filter(child => child.pid && child.exitCode === null && child.signalCode === null);
  if (alive.length === 0) return;
  await Promise.race([Promise.all(alive.map(child => child.result)), sleep(graceMs, undefined, { ref: false })]);
  for (const child of [...alive].reverse()) {
    if (child.exitCode !== null || child.signalCode !== null) continue;
    if (process.platform === 'win32') {
      const killer = spawn('taskkill.exe', ['/PID', String(child.pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore' });
      await new Promise(resolve => { killer.once('error', resolve); killer.once('exit', resolve); });
    } else child.kill('SIGTERM');
  }
}

function requestOK(url, signal) {
  return new Promise((resolve, reject) => {
    const req = http.get(url, { signal, timeout: 1000 }, response => {
      response.resume(); resolve(response.statusCode === 200);
    });
    req.on('timeout', () => req.destroy(new Error('Request timed out')));
    req.on('error', reject);
  });
}

export async function waitForHTTP(url, children, signal, timeoutMs = 60000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    signal.throwIfAborted();
    for (const child of children) {
      if (child.launchError || child.exitCode !== null || child.signalCode !== null) throw new Error('A launched service exited. See the log files printed above.');
    }
    try { if (await requestOK(url, signal)) return; } catch (error) { if (signal.aborted) throw error; }
    await sleep(250, undefined, { signal });
  }
  throw new Error(`Timed out waiting for ${url}. See the service logs.`);
}

async function outputCommand(command, args, cwd, children, signal) {
  const child = startProcess(command, args, { cwd, signal, stdio: ['ignore', 'pipe', 'pipe'] }, children);
  let output = '', errorOutput = '';
  child.stdout.on('data', data => { output += data; });
  child.stderr.on('data', data => { errorOutput += data; });
  const result = await child.result;
  if (result.error || result.code !== 0) throw new Error(`${command} failed. ${errorOutput.trim() || result.error?.message || 'Check that it is installed.'}`);
  return output.trim();
}

export function demoEnvironment(original, staticDir) {
  const env = Object.fromEntries(Object.entries(original).filter(([key]) => !key.toUpperCase().startsWith('SENTINEL_')));
  for (const key of ['SENTINEL_LLM_API_KEY', 'SENTINEL_LLM_ENDPOINT', 'SENTINEL_LLM_MODEL', 'SENTINEL_LLM_TIMEOUT', 'SENTINEL_TIMEOUT']) {
    if (original[key]) env[key] = original[key];
  }
  return {...env, SENTINEL_PORT:'8080', SENTINEL_STATIC_DIR:staticDir, GOPROXY:'off', GOSUMDB:'off', GOTOOLCHAIN:'local', npm_config_offline:'true', npm_config_update_notifier:'false'};
}

export async function verifyDemoWebsite(url, signal) {
  const origin=new URL(url).origin;
  const get=async(path)=>{const response=await fetch(new URL(path,url),{headers:{Origin:origin},signal:AbortSignal.any([signal,AbortSignal.timeout(5000)])});if(!response.ok)throw new Error(`Demo website asset failed (${response.status}): ${path}`);return response;};
  const html=await (await get('/')).text();
  const assets=[...html.matchAll(/(?:src|href)="(\/assets\/[^" ]+)"/g)].map(match=>match[1]);
  if(!assets.some(path=>path.endsWith('.js')))throw new Error('Demo website JavaScript is missing');
  for(const path of assets){const response=await get(path);const type=response.headers.get('content-type')||'';if(path.endsWith('.js')&&!type.includes('javascript')||path.endsWith('.css')&&!type.includes('text/css'))throw new Error(`Demo website asset has wrong content type: ${path}`);await response.arrayBuffer();}
}

async function launchDemo(root, options, children, signal) {
  const frontend=join(root,'frontend');
  if(!existsSync(join(frontend,'node_modules','vite','bin','vite.js'))) throw new Error('Demo requires prepared frontend dependencies. Run npm ci in frontend once while online, then retry.');
  const logDir=join(root,'.sentinel',`demo-launch-${Date.now()}-${process.pid}`);mkdirSync(logDir,{recursive:true});
  console.log(`Mode: LIVE SIMULATION (fresh database; synthetic traffic and discovery inputs)\nLogs: ${logDir}`);
  if(options.check){console.log('Demo prerequisites found. No services started.');return;}
  const env=demoEnvironment(process.env,join(frontend,'dist'));
  const logged=(name,command,args,cwd)=>{const fd=openSync(join(logDir,name+'.log'),'a');try{return startProcess(command,args,{cwd,env,stdio:['ignore',fd,fd]},children);}finally{closeSync(fd);}};
  const success=async(child)=>{const result=await abortable(child.result,signal);if(result.error||result.code!==0)throw new Error(`Demo build failed; see ${logDir}. Offline builds require cached Go modules and installed frontend dependencies.`);};
  console.log('Building Sentinel and website from local dependencies...');
  const binary=join(logDir,'sentinel.exe');
  await success(logged('build','go',['build','-o',binary,'./cmd/sentinel'],root));
  await success(logged('website-build','cmd.exe',['/d','/c','npm run build'],frontend));
  const backendArgs = options.clinic ? ['--clinic-seed'] : ['--demo-seed'];
  const backend=logged('backend',binary,backendArgs,root);
  await waitForHTTP('http://127.0.0.1:8080/api/health',[backend],signal);
  await verifyDemoWebsite('http://127.0.0.1:8080/',signal);
  console.log('Live simulation ready: http://127.0.0.1:8080/\nFresh isolated database path is in backend.log. Press Ctrl+C here to stop.');
  if(options.open) await outputCommand('cmd.exe',['/d','/c','start','""','http://127.0.0.1:8080/'],root,[],signal);
  const result=await abortable(backend.result,signal);throw new Error(`Demo backend stopped (${result.code}); see ${logDir}`);
}

async function main() {
  const options = parseOptions(process.argv.slice(2));
  if (options.help) {
    console.log('Run .\\start.cmd to start desktop capture and the website. Ctrl+C stops all services.\nOptions: --clinic (pre-seeded medical clinic scenario), --demo-seed (isolated offline presentation), --check (no capture/start), --database PATH, --interface NUMBER, --dumpcap PATH, --no-open');
    return;
  }
  if (process.platform !== 'win32') throw new Error('This launcher is for Windows.');
  const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
  const frontend = join(root, 'frontend');
  const children = [];
  const controller = new AbortController();
  let stopping = false;
  const interrupt = () => { stopping = true; controller.abort(); };
  process.on('SIGINT', interrupt);
  process.on('SIGTERM', interrupt);
  let logDir;
  let heartbeatTimer;
  try {
    await assertPortFree(8080);
    if(!options.demoSeed) await assertPortFree(5173);
    if(options.demoSeed){await launchDemo(root,options,children,controller.signal);return;}
    await outputCommand('go', ['version'], root, children, controller.signal);
    const args = ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', join(root, 'scripts', 'start-live-capture.ps1'), '-CheckOnly', '-AsJson'];
    if (options.interface) args.push('-Interface', options.interface);
    if (options.dumpcap) args.push('-DumpcapPath', options.dumpcap);
    const selected = JSON.parse(await outputCommand('powershell.exe', args, root, children, controller.signal));
    const database = liveDatabase(root, options.database);
    console.log(`Mode: Desktop capture\nAdapter: ${selected.Description}\nDatabase: ${database}`);
    if (options.check) { console.log('Startup checks passed. No packet capture or services started.'); return; }
    const run = new Date().toISOString().replace(/[:.]/g, '-') + '-' + process.pid;
    logDir = join(root, '.sentinel', run);
    mkdirSync(logDir, { recursive: true });
    mkdirSync(dirname(database), { recursive: true });
    const capture = join(logDir, 'traffic.pcap');
    const binary = join(logDir, 'sentinel.exe');
    console.log(`Logs and capture: ${logDir}`);
    const runLogged = (label, command, args, cwd, env = process.env) => {
      const log = join(logDir, label + '.log');
      const fd = openSync(log, 'a');
      let child;
      try { child = startProcess(command, args, { cwd, env, stdio: ['ignore', fd, fd] }, children); }
      finally { closeSync(fd); }
      child.log = log;
      return child;
    };
    const awaitSuccess = async child => {
      const result = await abortable(child.result, controller.signal);
      if (result.error || result.code !== 0) throw new Error(`Startup command failed. See ${child.log}`);
      controller.signal.throwIfAborted();
    };
    console.log('Building backend...');
    await awaitSuccess(runLogged('build', 'go', ['build', '-o', binary, './cmd/sentinel'], root));
    const vite = join(frontend, 'node_modules', 'vite', 'bin', 'vite.js');
    if (!existsSync(vite)) {
      console.log('Installing frontend dependencies (first run)...');
      await awaitSuccess(runLogged('install', 'cmd.exe', ['/d', '/c', 'npm ci'], frontend));
    }

    console.log('Starting packet capture...');
    const dumpcap = options.dumpcap || join(process.env.ProgramFiles || 'C:\\Program Files', 'Wireshark', 'dumpcap.exe');
    const captureChild = runLogged('capture', dumpcap, ['-i', selected.Device, '-F', 'pcap', '-p', '-s', '65535', '-w', capture], root);
    const captureDeadline = Date.now() + 15000;
    while (!existsSync(capture) || statSync(capture).size < 24) {
      if (captureChild.launchError || captureChild.exitCode !== null || captureChild.signalCode !== null) throw new Error(`Capture failed. See ${captureChild.log}`);
      if (Date.now() >= captureDeadline) throw new Error(`Capture file did not become ready. See ${captureChild.log}`);
      await sleep(200, undefined, { signal: controller.signal });
    }
    const captureToken = randomUUID();
    const env = backendEnvironment(process.env, database, capture, captureToken, selected.Index);
    console.log('Starting backend...');
    const backend = runLogged('backend', binary, [], root, env);
    const backendChildren = [backend, captureChild].filter(Boolean);
    await waitForHTTP('http://127.0.0.1:8080/api/health', backendChildren, controller.signal);
    const heartbeatURL = 'http://127.0.0.1:8080/api/live/learning/heartbeat';
    const apiToken = ['true', '1', 't'].includes((env.SENTINEL_AUTH_ENABLED || '').toLowerCase()) ? env.SENTINEL_AUTH_TOKEN || '' : '';
    await captureHeartbeat(heartbeatURL, captureToken, run, controller.signal, apiToken);
    let heartbeatBusy = false, heartbeatFailed = false;
    heartbeatTimer = setInterval(async () => {
      if (heartbeatBusy || stopping || captureChild.exitCode !== null || captureChild.signalCode !== null) return;
      heartbeatBusy = true;
      try {
        await captureHeartbeat(heartbeatURL, captureToken, run, controller.signal, apiToken);
        heartbeatFailed = false;
      } catch {
        if (!stopping && !heartbeatFailed) console.error('Capture coverage heartbeat unavailable; learning waits for verified coverage.');
        heartbeatFailed = true;
      } finally { heartbeatBusy = false; }
    }, 2000);
    console.log('Starting website...');
    const web = runLogged('frontend', process.execPath, [vite, '--host', 'localhost', '--port', '5173', '--strictPort'], frontend);
    await waitForHTTP('http://localhost:5173/', [web, ...backendChildren], controller.signal);
    console.log('\nSentinel is running: http://localhost:5173/\nCollection service and website are running. Check network coverage on the dashboard. Press Ctrl+C here to stop everything.');
    if (options.open) {
      // Fixed URL; no user-controlled text is passed to the command shell.
      const browser = startProcess('cmd.exe', ['/d', '/c', 'start', '""', 'http://localhost:5173/'], { windowsHide: true, stdio: 'ignore' }, []);
      await browser.result;
    }
    const exited = await abortable(Promise.race([...backendChildren, web].map(child => child.result.then(result => ({ child, result })))), controller.signal);
    if (!stopping) throw new Error(`A service stopped (exit ${exited.result.code}). See ${exited.child.log}`);
  } catch (error) {
    if (!stopping) {
      console.error(`\n${error.message}`);
      if (logDir) console.error(`Logs: ${logDir}`);
      process.exitCode = 1;
    }
  } finally {
    clearInterval(heartbeatTimer);
    console.log('Stopping launcher processes...');
    // Console Ctrl+C is also delivered to child console applications.
    await stopProcesses(children);
    process.removeListener('SIGINT', interrupt);
    process.removeListener('SIGTERM', interrupt);
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
