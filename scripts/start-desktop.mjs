import {migrateRuntime} from './migrate-runtime.mjs';
import {createRun} from './runtime-paths.mjs';
import {writeClientDeployment} from './client-deployment.mjs';
import {ensureServerSetup,loadAIEnvironment} from './server-setup.mjs';
// One command owns the website, shared portal, and one mode-specific collector.
import { existsSync, readFileSync, mkdirSync, openSync, closeSync, unlinkSync, renameSync, realpathSync } from 'node:fs';
import { resolve, join, dirname, sep } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { networkInterfaces } from 'node:os';
import {resolveLAN, certificateMatches} from './desktop-lan.mjs';
import {publicHTTPS,verifyPrivateDNS} from './public-https.mjs';
import { assertPortFree, assertLANPortFree, startProcess, abortable, waitForHTTP, verifyDemoWebsite, demoEnvironment } from './start-dev.mjs';

export function desktopPlan(root, options, settings = {}) {
  const mode = options.demoSeed ? 'demo' : 'live';
  const port = settings.port ?? 8083;
  if (!Number.isInteger(port) || port < 1024 || port > 65535) throw new Error('Desktop portal port must be an integer from 1024 to 65535');
  const path = (value, fallback) => resolve(root, value || fallback);
  // Real-mode overrides must never pull accounts, email secrets or captured data
  // into the demonstration. Keep every demo state file under one isolated root.
  const demoRoot = resolve(root, settings.demoRoot || '.sentinel/demo');
  if (options.demoSeed && [path(settings.dataDir, '.sentinel/live/portal'), path(settings.database, '.sentinel/live/collector.db'), path(settings.credentialFile, '.sentinel/live/collector-key.txt')].some(real => real === demoRoot || real.startsWith(demoRoot + sep) || demoRoot.startsWith(real + sep))) throw new Error('Demo storage must be separate from real storage');
  const dataDir = options.demoSeed ? join(demoRoot, 'portal') : path(settings.dataDir, '.sentinel/live/portal');
  const credential = options.demoSeed ? join(demoRoot, 'collector-key.txt') : path(settings.credentialFile, '.sentinel/live/collector-key.txt');
  const database = options.demoSeed ? join(demoRoot, 'collector.db') : path(options.database || settings.database, '.sentinel/live/collector.db');
  const url = `http://127.0.0.1:${port}`;
  const portalArgs = ['--listen', `127.0.0.1:${port}`, '--data-dir', dataDir, '--static-dir', join(root, 'frontend', 'dist'), '--desktop-credential-file', credential, '--desktop-mode', mode, '--email-sender-dir', join(root, '.sentinel', 'shared', 'email')];
  if(options.serverOnly) portalArgs.splice(portalArgs.indexOf('--desktop-credential-file'),2);
  if(options.serverOnly && database===join(dirname(credential),'collector.db')) portalArgs.push('--legacy-collector-directory',dirname(credential));
  if (options.demoSeed) portalArgs.push('--demo-accounts');
  if (settings.lanAddress) {
    if (!/^192\.168\.\d{1,3}\.\d{1,3}:\d+$|^10\.\d{1,3}\.\d{1,3}\.\d{1,3}:\d+$|^172\.(1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3}:\d+$/.test(settings.lanAddress) || !settings.tlsCert || !settings.tlsKey) throw new Error('LAN sharing requires a private IPv4 address:port and both TLS files in desktop-launch.json');
    portalArgs.push('--lan-listen', settings.lanAddress, '--tls-cert', path(settings.tlsCert), '--tls-key', path(settings.tlsKey));
  }
  if(settings.hostname && settings.lanAddress) portalArgs.push('--portal-hostname',settings.hostname);
  const browserURL = settings.lanAddress ? `https://${settings.hostname || settings.lanAddress.split(':')[0]}:${settings.lanAddress.split(':')[1]}` : url;
  return {mode, port, url, browserURL, dataDir, credential, database, portalArgs, demoRoot};
}

export function resetDemoStorage(root, directory = resolve(root, '.sentinel', 'demo')) {
  const dir = resolve(directory);
  const safeParent = resolve(root, '.sentinel');
  if (!dir.startsWith(safeParent + sep)) throw new Error('Demo reset requires a directory inside .sentinel');
  if (!existsSync(dir)) return undefined;
  for (const lock of [join(dir, 'portal', 'portal.lock'), join(dir, 'collector.db.collector.lock')]) {
    if (existsSync(lock)) throw new Error('Stop the demo before resetting it. Its data is locked; nothing was changed.');
  }
  const archive = resolve(root,'.sentinel','shared','archive');
  mkdirSync(archive,{recursive:true});
  if(realpathSync(dir).toLowerCase()!==dir.toLowerCase() || realpathSync(archive).toLowerCase()!==archive.toLowerCase())throw new Error('Demo reset refuses linked directories');
  const backup = resolve(archive, `demo-reset-${Date.now()}-${process.pid}`);
  if(!backup.startsWith(archive+sep))throw new Error('Invalid demo archive path');
  renameSync(dir, backup);
  return backup;
}

// Reclaim a PID marker only when the OS positively reports that its owner is
// gone. Permission failures, invalid markers and changed owners fail closed.
export function recoverStoppedLock(path, probe = pid => process.kill(pid, 0)) {
  let marker;
  try { marker = readFileSync(path, 'utf8'); } catch (error) { if (error.code === 'ENOENT') return false; throw error; }
  const value = marker.trim();
  if (!/^[1-9]\d*$/.test(value) || !Number.isSafeInteger(Number(value))) return false;
  try { probe(Number(value)); return false; } catch (error) { if (error.code !== 'ESRCH') return false; }
  try {
    if (readFileSync(path, 'utf8') !== marker) return false;
    unlinkSync(path);
    return true;
  } catch (error) { if (error.code === 'ENOENT') return false; throw error; }
}

export function removeOwnedLock(path, pid) {
  // Never clear another process's lock, including after a failed startup.
  try { if (readFileSync(path, 'utf8').trim() === String(pid)) unlinkSync(path); } catch (error) { if (error.code !== 'ENOENT') throw error; }
}

async function command(command, args, root, children, signal) {
  const child = startProcess(command, args, {cwd:root, signal, stdio:['ignore','pipe','pipe']}, children);
  let output = '', errors = '';
  child.stdout.on('data', chunk => { output += chunk; }); child.stderr.on('data', chunk => { errors += chunk; });
  const result = await abortable(child.result, signal);
  if (result.error || result.code !== 0) throw new Error(`${command} failed: ${errors.trim() || result.error?.message || result.code}`);
  return output.trim();
}

export async function launchDesktop(root, options, children, signal) {
  if (!options.check && !process.env.SENTINEL_DESKTOP_CONFIG) migrateRuntime(root);
  if(options.serverOnly&&!options.check)await ensureServerSetup(root,{signal,force:options.setup});
  const settingsPath = process.env.SENTINEL_DESKTOP_CONFIG || join(root, '.sentinel', 'shared', 'config', 'desktop-launch.json');
  let settings = existsSync(settingsPath) ? JSON.parse(readFileSync(settingsPath, 'utf8').replace(/^\uFEFF/, '')) : {};
  let preferred=[];
  if (settings.lanSharing !== false) {
    try {
      if(process.platform==='win32') {
        const output=await command('powershell.exe',['-NoProfile','-Command',"@(Get-NetIPConfiguration -ErrorAction Stop | Where-Object { $_.IPv4DefaultGateway } | Sort-Object { $_.NetIPv4Interface.InterfaceMetric } | ForEach-Object { $_.IPv4Address.IPAddress }) | ConvertTo-Json -Compress"],root,children,signal);
        preferred=JSON.parse(output||'[]'); if(!Array.isArray(preferred))preferred=[preferred];
      } else {
        const routes=JSON.parse(await command('ip',['-j','route','show','default'],root,children,signal));
        preferred=routes.flatMap(route=>(networkInterfaces()[route.dev]||[]).map(a=>a.address));
      }
    } catch { signal.throwIfAborted(); }
  }
  settings=resolveLAN(settings,networkInterfaces(),preferred);
  const publicTLS=settings.lanSharing===false?undefined:publicHTTPS(root);
  if(publicTLS){
    if(!settings.lanAddress)throw new Error('Browser-trusted LAN HTTPS needs an active private LAN adapter');
    settings={...settings,hostname:publicTLS.hostname,tlsCert:publicTLS.pem,tlsKey:publicTLS.pem};
  }
  let renewDirectory;
  if(!publicTLS && settings.lanAddress && !certificateMatches(root,settings)) {
    const directory=join(root,'.sentinel','shared','https','local');
    settings={...settings,tlsCert:join(directory,'server.crt'),tlsKey:join(directory,'server.key')};
    if(!certificateMatches(root,settings)) renewDirectory=directory;
    console.log(`LAN trust certificate (install once on connecting devices): ${join(directory,'sentinel-lan-ca.crt')}`);
  }
  if(settings.lanSharing!==false && !settings.lanAddress) console.log('No private LAN adapter available. This run is local-only; restart after connecting to your LAN.');
  const plan = desktopPlan(root, options, settings);
  const desktopVersion=JSON.parse(readFileSync(join(root,'desktop','package.json'),'utf8')).version;
  plan.portalArgs.push('--windows-installer',join(root,'desktop','dist',`Sentinel Setup ${desktopVersion}.exe`));
  await assertPortFree(plan.port);
  if (settings.lanAddress) { const [host,port]=settings.lanAddress.split(':'); await assertLANPortFree(host,Number(port)); }
  const windows = process.platform === 'win32';
  const dumpcap = options.dumpcap || (windows ? join(process.env.ProgramFiles || 'C:\\Program Files','Wireshark','dumpcap.exe') : 'dumpcap');
  await command('go', ['version'], root, children, signal);
  if(publicTLS){
    if(options.check){
      if(!existsSync(publicTLS.tokenFile)||!readFileSync(publicTLS.tokenFile,'utf8').trim())throw new Error('Save your DuckDNS token privately in its configured token file');
      console.log('Public HTTPS configuration detected. Issuance and DNS updates run on normal launch.');
    }else{
      console.log('Preparing browser-trusted HTTPS through DNS verification; Sentinel stays LAN-only...');
      console.log(await command('go',['run','./cmd/sentinel-domain-cert','--config',publicTLS.path,'--data-dir',publicTLS.directory,'--address',settings.lanAddress.split(':')[0]],root,children,signal));
      await verifyPrivateDNS(publicTLS.hostname,settings.lanAddress.split(':')[0],undefined,{signal});
    }
  }
  if(renewDirectory) {
    if(!options.check) console.log(await command('go',['run','./cmd/sentinel-lan-cert','--ensure','--ip',settings.lanAddress.split(':')[0],'--out',renewDirectory],root,children,signal));
    else console.log('LAN TLS certificate will be created or renewed automatically on launch.');
  }
  let selected;
  if (!options.serverOnly && !options.demoSeed && windows) {
    const args = ['-NoProfile','-ExecutionPolicy','Bypass','-File',join(root,'scripts','start-live-capture.ps1'),'-CheckOnly','-AsJson'];
    if (options.interface) args.push('-Interface',options.interface);
    if (options.dumpcap) args.push('-DumpcapPath',options.dumpcap);
    selected = JSON.parse(await command('powershell.exe',args,root,children,signal));
  }
  if (!options.serverOnly && !options.demoSeed && !windows) {
    const device=options.interface || Object.entries(networkInterfaces()).find(([,addresses])=>addresses?.some(a=>!a.internal && a.family==='IPv4'))?.[0];
    if (!device) throw new Error('No active network interface found. Supply --interface NAME.');
    await command(dumpcap,['-i',device,'-L'],root,children,signal);
    selected={Device:device,Description:device};
  }
  const frontend = join(root,'frontend');
  const installed = existsSync(join(frontend,'node_modules','vite','bin','vite.js'));
  if (options.demoSeed && !installed) throw new Error('Install frontend dependencies once with npm ci in frontend before using the offline demo');
  console.log(`Mode: ${options.serverOnly ? 'SHARED SERVER' : options.demoSeed ? 'DEMO SIMULATION' : 'REAL NETWORK'}${selected ? `\nAdapter: ${selected.Description}` : ''}\nShared portal: ${plan.browserURL}${options.serverOnly ? '\nCollection runs in the Sentinel desktop app on each monitored computer.' : `\nSource database: ${plan.database}`}`);
  if (options.check) { console.log('Checks passed. No services, capture, pairing files or databases created.'); return; }
  for (const lock of [join(plan.dataDir, 'portal.lock'), plan.database + '.collector.lock']) {
    if (recoverStoppedLock(lock)) console.log('Recovered a stale service lock from a stopped process.');
  }
  if (options.resetDemo) {
    const backup = resetDemoStorage(root, plan.demoRoot);
    console.log(backup ? `Previous demo archived at: ${backup}` : 'Starting a fresh demo.');
  }
  const logDir = createRun(root,'logs',`desktop-${plan.mode}`);
  mkdirSync(logDir,{recursive:true});
  const aiEnvironment=loadAIEnvironment(root);
  const env = demoEnvironment(process.env,join(frontend,'dist'));
  for(const key of Object.keys(env))if(key.startsWith('SENTINEL_LLM_'))delete env[key];
  if (!options.demoSeed) { delete env.GOPROXY; delete env.GOSUMDB; delete env.npm_config_offline; }
  if (selected?.Index) env.SENTINEL_DISCOVERY_INTERFACE_INDEX = String(selected.Index);
  const logged = (name, command, args, cwd = root) => {
    const log = join(logDir, name+'.log'); const fd = openSync(log,'a');
    try { const child = startProcess(command,args,{cwd,env:name==='portal'?{...env,...aiEnvironment}:env,stdio:['ignore',fd,fd]},children); child.log=log; return child; }
    finally { closeSync(fd); }
  };
  const success = async child => { const result = await abortable(child.result,signal); if (result.error || result.code !== 0) throw new Error(`Build failed. See ${child.log}`); };
  console.log(`Building portal, collector and website...\nLogs: ${logDir}`);
  // Stable binary paths retain the operator's application-specific firewall rules.
  const binDir = resolve(root,settings.binDir || '.sentinel/shared/bin');
  mkdirSync(binDir,{recursive:true});
  const portalBinary = join(binDir,'sentinel-portal'+(windows?'.exe':''));
  const collectorBinary = join(binDir,'sentinel-collector'+(windows?'.exe':''));
  const domainBinary=join(binDir,'sentinel-domain-cert'+(windows?'.exe':''));
  if(publicTLS)await success(logged('domain-cert-build','go',['build','-o',domainBinary,'./cmd/sentinel-domain-cert']));
  await success(logged('portal-build','go',['build','-o',portalBinary,'./cmd/sentinel-portal']));
  if(!options.serverOnly) await success(logged('collector-build','go',['build','-o',collectorBinary,'./cmd/sentinel-collector']));
  const npm = windows ? 'cmd.exe' : 'npm';
  if (!installed) await success(logged('website-install',npm,windows?['/d','/c','npm ci']:['ci'],frontend));
  await success(logged('website-build',npm,windows?['/d','/c','npm run build']:['run','build'],frontend));
  const portal = logged('portal',portalBinary,plan.portalArgs);
  // main() cleans only these exact locks after its tracked children have exited.
  portal.ownedLock = join(plan.dataDir,'portal.lock');
  await waitForHTTP(plan.url+'/',[portal],signal);
  await verifyDemoWebsite(plan.url,signal);
  const maintenance=publicTLS?logged('https-maintenance',domainBinary,['--config',publicTLS.path,'--data-dir',publicTLS.directory,'--address',settings.lanAddress.split(':')[0],'--watch']):undefined;
  if (options.demoSeed) console.log(`Demo accounts: John Manager (john@clinic.com), Bob IT (tech@clinic.test).\nTheir generated demo-only passwords are in: ${join(plan.dataDir, 'demo-accounts.json')}\nReal accounts, workspace email preferences and capture databases are not used. All demo emails are simulated locally; no messages are sent to real inboxes. Message files are saved in the demo portal demo-mail folder.`);
  console.log(`\nSentinel ready: ${plan.browserURL}\nPress Ctrl+C in this terminal to stop ${options.serverOnly ? 'the shared server' : 'the portal and collector'}. Browser sign-out does not stop ${options.serverOnly ? 'the server' : 'them'}.`);
  if (options.open && windows) await command('cmd.exe',['/d','/c','start','""',plan.browserURL],root,[],signal);
  else if(options.open && (process.env.DISPLAY || process.env.WAYLAND_DISPLAY)) {
    try { await command('xdg-open',[plan.browserURL],root,[],signal); } catch { console.log('Open the Sentinel ready URL in your browser.'); }
  }
  if(options.serverOnly) {
    if(settings.lanAddress)writeClientDeployment(root,plan.browserURL,plan.mode);
    console.log('Shared server ready. Build the desktop installer here to include this server address automatically. No local capture was started.');
    const ended=await abortable(Promise.race([portal,...(maintenance?[maintenance]:[])].map(child=>child.result.then(result=>({child,result})))),signal);
    throw new Error(`A server service stopped (${ended.result.code}). See ${ended.child.log}`);
  }
  if (!existsSync(plan.credential)) console.log('Sign in to your account. Your own collector connects automatically on first use; future launches reconnect without the browser.');
  while (!existsSync(plan.credential)) {
    signal.throwIfAborted();
    if (portal.exitCode !== null || portal.signalCode !== null || portal.launchError) throw new Error(`Portal stopped. See ${portal.log}`);
    await sleep(250,undefined,{signal});
  }
  mkdirSync(dirname(plan.database),{recursive:true});
  const args = ['--portal',plan.url,'--credential-file',plan.credential,'--database',plan.database];
  if (options.demoSeed) args.push('--demo-seed');
  else args.push('--interface',selected.Device,'--dumpcap',dumpcap);
  const collector = logged('collector',collectorBinary,args);
  collector.ownedLock = plan.database+'.collector.lock';
  console.log('Collector started automatically. Saved data and account settings are retained between launches.');
  const ended = await abortable(Promise.race([portal,collector,...(maintenance?[maintenance]:[])].map(child => child.result.then(result => ({child,result})))),signal);
  throw new Error(`A service stopped (${ended.result.code}). See ${ended.child.log}`);
}
