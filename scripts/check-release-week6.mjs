import { spawn, spawnSync } from 'node:child_process';
import { mkdirSync, writeFileSync, readFileSync, existsSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'node:net';
import { once } from 'node:events';

export function releaseOptions(args) {
  if (args.some(arg => arg !== '--skip-docker')) throw new Error('Only --skip-docker is supported');
  return { skipDocker: args.includes('--skip-docker') };
}

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const checkEnv = Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('SENTINEL_')));
function execute(command, args, options = {}) {
  console.log(`Checking ${command} ${args.join(' ')}`);
  const result = spawnSync(command, args, { cwd: root, env:checkEnv, encoding: 'utf8', windowsHide: true, timeout: 600000, maxBuffer: 16*1024*1024, ...options });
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
  const environment = Object.fromEntries(Object.entries(process.env).filter(([key])=>!key.startsWith('SENTINEL_')));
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
    const diagnostics=await fetch(base+'/api/health/diagnostics').then(r=>r.json());
    if(diagnostics.storage?.mode!=='sqlite') throw new Error('SQLite diagnostics missing');
    writeFileSync(join(output,'diagnostics.json'),JSON.stringify(diagnostics,null,2));
    const website=await fetch(base+'/').then(r=>r.text());if(!website.includes('<html'))throw new Error('Static website smoke failed');
    for(const format of ['json','markdown','html']) execute(binary('report-summary'),['-url',base,'-format',format,'-out',join(output,`audit.${format==='markdown'?'md':format}`)],{env:environment});
    JSON.parse(readFileSync(join(output,'audit.json'),'utf8'));
    const preview=JSON.parse(execute(binary('sentinel-prune'),['-database',database,'-days','1'],{env:environment}));
    if(!preview.dryRun || preview.deleted!==0)throw new Error('Prune preview changed data');
    const applied=JSON.parse(execute(binary('sentinel-prune'),['-database',database,'-days','1','-apply'],{env:environment}));
    if(applied.dryRun)throw new Error('Prune apply did not run');
    writeFileSync(join(output,'prune.json'),JSON.stringify({preview,applied},null,2));
  } finally {
    // Only this fixture process is owned by the check. Never stop user services.
    if(!child.launchError && child.exitCode===null)child.kill();
    if(!child.launchError && child.exitCode===null)await once(child,'exit');
    writeFileSync(join(output,'smoke.log'),log);
  }
}

export async function main(args=process.argv.slice(2)) {
  const options=releaseOptions(args);
  const output=join(root,'.sentinel',`release-week6-${new Date().toISOString().replaceAll(/[:.]/g,'-')}-${process.pid}`);
  mkdirSync(output,{recursive:true});
  const report={checkedAt:new Date().toISOString(),steps:[],docker:options.skipDocker?'skipped':'pending',complete:false};
  const step=async(name,fn)=>{console.log(`\n${name}`);await fn();report.steps.push(name);writeFileSync(join(output,'release.json'),JSON.stringify(report,null,2));};
  try {
    if(!options.skipDocker)execute('docker',['info']);
    const tests=readdirSync(join(root,'scripts')).filter(name=>name.endsWith('.test.mjs')).map(name=>'scripts/'+name);
    await step('JavaScript regression checks',()=>execute(process.execPath,['--test',...tests]));
    await step('Go regression checks',()=>execute('go',['test','-count=1','-timeout','5m','./internal/...','./cmd/...']));
    const npm=(command)=>process.platform==='win32'?execute('cmd.exe',['/d','/c','npm',...command],{cwd:join(root,'frontend')}):execute('npm',command,{cwd:join(root,'frontend')});
    await step('Frontend lint and build',()=>{npm(['run','lint']);npm(['run','build']);});
    const native=join(output,'native');mkdirSync(native);
    await step('Native CLI builds',()=>execute('go',['build','-o',native+'/','./cmd/...'],{env:{...checkEnv,CGO_ENABLED:'0',GOOS:process.platform==='win32'?'windows':process.platform,GOARCH:process.arch==='x64'?'amd64':process.arch}}));
    for(const [os,arch]of [['linux','amd64'],['linux','arm64'],['windows','amd64']]){
      const target=join(output,`${os}-${arch}`);mkdirSync(target);
      await step(`Cross-build ${os}/${arch}`,()=>execute('go',['build','-o',target+'/','./cmd/...'],{env:{...checkEnv,CGO_ENABLED:'0',GOOS:os,GOARCH:arch}}));
    }
    await step('Fixture API, website, export and pruning smoke',()=>smoke(native,output));
    if(!options.skipDocker){
      const image=`sentinel-release-check:${process.pid}`;
      await step('Docker image build',()=>execute('docker',['build','-t',image,'.']));
      await step('Docker fixture smoke',()=>{
        // No host captures/DB mounts, capability grants, ports or network access.
        const container=`sentinel-release-smoke-${process.pid}`;
        try {
        const raw=execute('docker',['run','--name',container,'--rm','--network','none','--entrypoint','/bin/sh',image,'-c','SENTINEL_COLLECTOR_SOURCE=fixture SENTINEL_FIXTURE_SCENARIO=volume-spike SENTINEL_RETENTION_DAYS=0 /app/sentinel >/tmp/smoke.log 2>&1 & p=$!; trap "kill $p 2>/dev/null || true" EXIT; i=0; until wget -qO /tmp/health http://127.0.0.1:8080/api/health; do i=$((i+1)); [ "$i" -lt 30 ] || { cat /tmp/smoke.log; exit 1; }; sleep 1; done; wget -qO /tmp/ui http://127.0.0.1:8080/ && grep -q "<html" /tmp/ui && wget -qO- http://127.0.0.1:8080/api/health/diagnostics'],{timeout:90000});
        if(JSON.parse(raw).storage?.mode!=='sqlite')throw new Error('Docker storage diagnostics missing');
        } finally {
          spawnSync('docker',['rm','--force',container],{cwd:root,env:checkEnv,windowsHide:true,timeout:15000,stdio:'ignore'});
        }
      });report.docker='passed';
    }
    report.complete=!options.skipDocker;
    console.log(`${report.complete?'FULL RELEASE CHECK PASSED':'LOCAL CHECKS PASSED; DOCKER NOT VERIFIED'}\nReport: ${join(output,'release.json')}`);
    return report;
  } catch(error){report.error=error.message;throw error;} finally{writeFileSync(join(output,'release.json'),JSON.stringify(report,null,2));}
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))main().catch(error=>{console.error(error.message);process.exitCode=1;});
