import {createRun} from './runtime-paths.mjs';
// Windows development launcher. Capture metadata and secrets stay local.
import { spawn } from 'node:child_process';
import { existsSync, mkdirSync, openSync, closeSync } from 'node:fs';
import { dirname, resolve, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createConnection, createServer } from 'node:net';
import http from 'node:http';
import { setTimeout as sleep } from 'node:timers/promises';

export function parseOptions(args) {
  const options = { open: true, check: false };
  for (let i = 0; i < args.length; i++) {
    const key = args[i];
    if (key === '--demo-seed') options.demoSeed = true;
    else if (key === '--server-only') options.serverOnly = true;
    else if (key === '--setup') options.setup = true;
    else if (key === '--reset-demo') options.resetDemo = true;
    else if (key === '--clinic') { options.demoSeed = true; options.clinic = true; }
    else if (key === '--no-open') options.open = false;
    else if (key === '--check') options.check = true;
    else if (key === '--help') options.help = true;
    else if (['--database', '--interface', '--dumpcap'].includes(key)) {
      if (!args[i + 1] || args[i + 1].startsWith('--')) throw new Error(`Missing value for ${key}`);
      options[key.slice(2)] = args[++i];
    } else throw new Error(`Unknown option: ${key}`);
  }
  if(options.demoSeed && (options.database || options.interface || options.dumpcap)) throw new Error('--demo-seed uses its separate simulation database and does not accept capture options or database overrides');
  if(options.setup&&!options.serverOnly)throw new Error('--setup is for the shared server. Run .\\start-server.cmd --setup');
  if (options.resetDemo && (!options.demoSeed || options.clinic)) throw new Error('--reset-demo requires --demo-seed and cannot reset real capture or --clinic');
  return options;
}

export function assertPortFree(port, hosts = ['127.0.0.1', '::1']) {
  // Windows can allow a wildcard bind alongside an existing loopback listener.
  // Probe both loopback families so an old Vite cannot masquerade as ours.
  return Promise.all(hosts.map(host => new Promise((resolve, reject) => {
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

// A firewall can silently drop connections to a free LAN port. Check the local
// bind directly instead; this also rejects a stale/nonlocal configured address.
export function assertLANPortFree(host, port) {
  return new Promise((resolve, reject) => {
    const server = createServer(socket => socket.destroy());
    server.once('error', error => {
      const detail = error.code === 'EADDRINUSE' ? `LAN port ${port} is already in use. Stop the previous Sentinel launcher.`
        : error.code === 'EADDRNOTAVAIL' ? `LAN address ${host} changed during startup. Run the launcher again to detect the current address.`
        : `Cannot bind LAN address ${host}:${port}: ${error.code}`;
      reject(new Error(detail));
    });
    server.listen({ host, port, exclusive: true }, () => server.close(error => error ? reject(error) : resolve()));
  });
}

export function startProcess(command, args, options, children) {
  const child = spawn(command, args, { windowsHide: true, detached: process.platform !== 'win32', ...options });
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
  if (process.platform === 'win32') await Promise.race([Promise.all(alive.map(child => child.result)), sleep(graceMs, undefined, { ref: false })]);
  for (const child of [...alive].reverse()) {
    if (child.exitCode !== null || child.signalCode !== null) continue;
    if (process.platform === 'win32') {
      const killer = spawn('taskkill.exe', ['/PID', String(child.pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore' });
      await new Promise(resolve => { killer.once('error', resolve); killer.once('exit', resolve); });
    } else {
      try { process.kill(-child.pid, 'SIGTERM'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
    }
    await Promise.race([child.result, sleep(3000)]);
    if (process.platform !== 'win32') {
      try { process.kill(-child.pid, 'SIGKILL'); } catch (error) { if (error.code !== 'ESRCH') throw error; }
    }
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
  const logDir=createRun(root,'logs','demo-launch');mkdirSync(logDir,{recursive:true});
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
    console.log('Shared server for desktop clients: .\\start-server.cmd (no capture; opens setup when required). Reconfigure: .\\start-server.cmd --setup. Legacy combined launch: .\\start.cmd, or .\\start.cmd --demo-seed for simulated data. Ctrl+C stops launched services.\nOptions: --server-only (server without capture), --setup (server operator wizard), --clinic (legacy clinic), --demo-seed (isolated demo), --reset-demo (with --demo-seed), --check (no capture/start), --database PATH, --interface NUMBER, --dumpcap PATH, --no-open');
    return;
  }
  if (!['win32','linux'].includes(process.platform)) throw new Error('The desktop launcher supports Windows and Linux.');
  const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
  const children = [];
  const controller = new AbortController();
  let stopping = false;
  const interrupt = () => { stopping = true; controller.abort(); };
  process.on('SIGINT', interrupt);
  process.on('SIGTERM', interrupt);
  try {
    if (options.clinic) {
      await assertPortFree(8080);
      await launchDemo(root, options, children, controller.signal);
    } else {
      const { launchDesktop } = await import('./start-desktop.mjs');
      await launchDesktop(root, options, children, controller.signal);
    }
  } catch (error) {
    if (!stopping) {
      console.error(`\n${error.message}`);
      process.exitCode = 1;
    }
  } finally {
    console.log('Stopping launcher processes...');
    // Console Ctrl+C is also delivered to child console applications.
    await stopProcesses(children);
    const { removeOwnedLock } = await import('./start-desktop.mjs');
    for (const child of children) {
      if (child.ownedLock && child.pid && (child.exitCode !== null || child.signalCode !== null)) removeOwnedLock(child.ownedLock, child.pid);
    }
    process.removeListener('SIGINT', interrupt);
    process.removeListener('SIGTERM', interrupt);
  }
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
