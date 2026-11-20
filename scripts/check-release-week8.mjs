import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, writeFileSync, readFileSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'node:net';
import { once } from 'node:events';
import os from 'node:os';
import { main as checkEdge, platforms, imageTag } from './check-edge.mjs';

export function releaseOptions(args) {
  if (args.some(arg => arg !== '--skip-docker')) throw new Error('Only --skip-docker is supported');
  return { skipDocker: args.includes('--skip-docker') };
}

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const checkEnv = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.toUpperCase().startsWith('SENTINEL_') && !['GOOS','GOARCH','CGO_ENABLED'].includes(key.toUpperCase())));
let commandLog = '';
export function assertNonRoot(user) {
  if (!user || ['root', '0'].includes(user.split(':')[0])) throw new Error('Container must configure a non-root user');
}
export async function trackedStep(report, name, fn, persist) {
  const step = { name, status: 'running', startedAt: new Date().toISOString() };
  report.steps.push(step); persist();
  try { const value = await fn(); step.status = 'passed'; return value; }
  catch (error) { step.status = 'failed'; step.error = error.message; throw error; }
  finally { step.finishedAt = new Date().toISOString(); step.durationMs = Date.parse(step.finishedAt) - Date.parse(step.startedAt); persist(); }
}
function execute(command, args, options = {}) {
  console.log(`Checking ${command} ${args.join(' ')}`);
  const result = spawnSync(command, args, { cwd: root, env:checkEnv, encoding: 'utf8', windowsHide: true, timeout: 600000, maxBuffer: 16*1024*1024, ...options });
  commandLog += `\n> ${command} ${args.join(' ')}\n${result.stdout || ''}${result.stderr || ''}\n${result.error?.message || ''}\n`;
  if (result.error || result.status !== 0) throw new Error(`${command} failed: ${result.error?.message || result.stderr || result.stdout}`);
  return result.stdout || '';
}
async function unusedPort() {
  const server = createServer(); server.listen(0, '127.0.0.1'); await once(server, 'listening');
  const port = server.address().port; await new Promise(resolve => server.close(resolve)); return port;
}
async function waitReady(url, child) {
  const deadline = Date.now()+20000;
  while (Date.now()<deadline) {
    if (child.launchError || child.exitCode !== null) throw new Error('Smoke backend exited before readiness');
    try { const r=await fetch(url,{signal:AbortSignal.timeout(1000)}); if(r.ok) return; } catch { /* readiness retry */ }
    await new Promise(resolve=>setTimeout(resolve,100));
  }
  throw new Error('Smoke backend readiness timed out');
}
async function smoke(native, output) {
  const extension = process.platform === 'win32' ? '.exe' : '';
  const binary = name => join(native, name+extension);
  const environment = {...checkEnv};
  const evaluation=JSON.parse(execute(binary('evaluate'),[],{env:environment}));
  writeFileSync(join(output,'evaluation.json'),JSON.stringify(evaluation,null,2));
  const port=await unusedPort();const database=join(output,'smoke.db');
  Object.assign(environment,{SENTINEL_DATABASE_PATH:database,SENTINEL_PORT:String(port),SENTINEL_FIXTURE_SCENARIO:'volume-spike',SENTINEL_COLLECTOR_SOURCE:'fixture',SENTINEL_RETENTION_DAYS:'0',SENTINEL_STATIC_DIR:join(root,'frontend','dist')});
  const child=spawn(binary('sentinel'),[],{cwd:root,env:environment,windowsHide:true,stdio:['ignore','pipe','pipe']});
  child.once('error', error=>{child.launchError=error});
  let log='';child.stdout.on('data',data=>{log+=data});child.stderr.on('data',data=>{log+=data});
  try {
    await waitReady(`http://127.0.0.1:${port}/api/health`,child);
    const base=`http://127.0.0.1:${port}`;
    const diagnostics=await fetch(base+'/api/health/diagnostics',{signal:AbortSignal.timeout(5000)}).then(r=>{if(!r.ok)throw new Error('Diagnostics HTTP failure');return r.json();});
    if(diagnostics.storage?.mode!=='sqlite') throw new Error('SQLite diagnostics missing');
    writeFileSync(join(output,'diagnostics.json'),JSON.stringify(diagnostics,null,2));
    const website=await fetch(base+'/',{signal:AbortSignal.timeout(5000)}).then(r=>{if(!r.ok)throw new Error('Website HTTP failure');return r.text();});if(!website.includes('<html'))throw new Error('Static website smoke failed');
    for(const format of ['json','markdown','html']) execute(binary('report-summary'),['-url',base,'-format',format,'-out',join(output,`audit.${format==='markdown'?'md':format}`)],{env:environment});
    JSON.parse(readFileSync(join(output,'audit.json'),'utf8'));
    if(!readFileSync(join(output,'audit.html'),'utf8').includes('<svg'))throw new Error('HTML audit chart missing');
    if(!readFileSync(join(output,'audit.md'),'utf8').trim())throw new Error('Markdown audit empty');
    const preview=JSON.parse(execute(binary('sentinel-prune'),['-database',database,'-days','1'],{env:environment}));
    if(!preview.dryRun || preview.deleted!==0)throw new Error('Prune preview changed data');
    const applied=JSON.parse(execute(binary('sentinel-prune'),['-database',database,'-days','1','-apply'],{env:environment}));
    if(applied.dryRun)throw new Error('Prune apply did not run');
    writeFileSync(join(output,'prune.json'),JSON.stringify({preview,applied},null,2));
  } finally {
    // Only this fixture process is owned by the check. Never stop user services.
    if(!child.launchError && child.exitCode===null)child.kill();
    if(!child.launchError && child.exitCode===null)await Promise.race([once(child,'exit'),new Promise((_,reject)=>{const timer=setTimeout(()=>reject(new Error('Owned smoke backend did not stop')),10000);timer.unref();})]);
    writeFileSync(join(output,'smoke.log'),log);
  }
}

export async function main(args=process.argv.slice(2)) {
  const options=releaseOptions(args);
  const output=join(root,'.sentinel',`release-week8-${new Date().toISOString().replaceAll(/[:.]/g,'-')}-${process.pid}`);
  mkdirSync(output,{recursive:true});
  const report={schemaVersion:2,checkedAt:new Date().toISOString(),platform:{os:process.platform,arch:process.arch,logicalCPUs:os.cpus().length,node:process.version},steps:[],docker:options.skipDocker?'skipped':'pending',complete:false,physicalHardwareTested:false};
  const persist=()=>writeFileSync(join(output,'release.json'),JSON.stringify(report,null,2));
  persist();
  const step=async(name,fn)=>{console.log(`\n${name}`);commandLog='';try{return await trackedStep(report,name,fn,persist);}finally{const log=`step-${report.steps.length}.log`;writeFileSync(join(output,log),commandLog);report.steps.at(-1).log=log;persist();}};
  try {
    if(!options.skipDocker)await step('Docker preflight',()=>execute('docker',['info']));
    await step('Toolchain versions',()=>{report.platform.go=execute('go',['version']).trim();});
    await step('Go formatting',()=>{if(execute('gofmt',['-l','internal','cmd']).trim())throw new Error('Go source needs gofmt');});
    await step('Go static analysis',()=>execute('go',['vet','./...']));
    const tests=readdirSync(join(root,'scripts')).filter(name=>name.endsWith('.test.mjs')).map(name=>'scripts/'+name);
    await step('JavaScript regression checks',()=>execute(process.execPath,['--test',...tests]));
    await step('Go regression checks',()=>execute('go',['test','-count=1','-timeout','5m','./...']));
    const npm=(command)=>process.platform==='win32'?execute('cmd.exe',['/d','/c','npm',...command],{cwd:join(root,'frontend')}):execute('npm',command,{cwd:join(root,'frontend')});
    await step('Frontend lint',()=>npm(['run','lint']));
    await step('Frontend Vitest suite',()=>npm(['test']));
    await step('Frontend production build',()=>npm(['run','build']));
    const native=join(output,'native');mkdirSync(native);
    await step('Native CLI builds',()=>execute('go',['build','-o',native+'/','./cmd/...'],{env:{...checkEnv,CGO_ENABLED:'0',GOOS:process.platform==='win32'?'windows':process.platform,GOARCH:process.arch==='x64'?'amd64':process.arch}}));
    for(const [os,arch]of [['linux','amd64'],['linux','arm64'],['windows','amd64']]){
      const target=join(output,`${os}-${arch}`);mkdirSync(target);
      await step(`Cross-build ${os}/${arch}`,()=>execute('go',['build','-o',target+'/','./cmd/...'],{env:{...checkEnv,CGO_ENABLED:'0',GOOS:os,GOARCH:arch}}));
    }
    await step('Fixture API, website, export and pruning smoke',()=>smoke(native,output));
    if(!options.skipDocker){
      await step('AMD64/ARM64 container smoke and edge archive',()=>{
        report.edge=checkEdge([]);
        if(!report.edge.complete || report.edge.platforms.length!==platforms.length)throw new Error('Edge packaging incomplete');
        for(const platform of platforms){
          const tag=imageTag(platform.split('/')[1]);
          const user=JSON.parse(execute('docker',['image','inspect',tag,'--format','{{json .Config.User}}']));
          assertNonRoot(user);
        }
      });report.docker='passed';
    } else {
      report.steps.push({name:'AMD64/ARM64 container smoke and edge archive',status:'skipped',reason:'Explicit --skip-docker'});
    }
    report.complete=!options.skipDocker;
    console.log(report.complete?'FULL RELEASE CHECK PASSED':'LOCAL CHECKS PASSED; DOCKER NOT VERIFIED');
    return report;
  } catch(error){report.error=error.message;if(!options.skipDocker && report.docker==='pending')report.docker='not-verified';throw error;} finally{report.finishedAt=new Date().toISOString();persist();console.log(`Report: ${join(output,'release.json')}`);}
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))main().catch(error=>{console.error(error.message);process.exitCode=1;});
