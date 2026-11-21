import {createRun} from './runtime-paths.mjs';
import {spawnSync} from 'node:child_process';
import {mkdirSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const root=resolve(import.meta.dirname,'..');
export function main(){
 const dir=createRun(root,'checks','linux-launcher');mkdirSync(dir,{recursive:true});
 const name=`sentinel-linux-launcher-${process.pid}`;
 const report={startedAt:new Date().toISOString(),complete:false,nativeCaptureTested:false,network:'none',user:'node'};
 const run=(stage,args)=>{
  console.log(`Linux launcher check: ${stage}`);
  const result=spawnSync('docker',args,{cwd:root,windowsHide:true,encoding:'utf8',timeout:600000,maxBuffer:8*1024*1024});
  writeFileSync(join(dir,stage+'.log'),`${result.stdout||''}${result.stderr||''}`);
  if(result.error||result.status!==0)throw new Error(`${stage} failed: see ${join(dir,stage+'.log')}`);
 };
 try{
  run('build',['build','-f','scripts/Dockerfile.launcher-check','-t','sentinel-launcher-check:local','.']);
  run('run',['run','--rm','--name',name,'--network','none','--cap-drop','ALL','--security-opt','no-new-privileges:true','sentinel-launcher-check:local']);
  report.complete=true;console.log('LINUX SIMULATION LAUNCHER CHECK PASSED');return report;
 }catch(error){report.error=error.message;throw error;}
 finally{
  spawnSync('docker',['rm','-f',name],{windowsHide:true,stdio:'ignore',timeout:15000});
  report.finishedAt=new Date().toISOString();writeFileSync(join(dir,'report.json'),JSON.stringify(report,null,2));console.log(`Linux launcher report: ${join(dir,'report.json')}`);
 }
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){try{main()}catch(error){console.error(error.message);process.exitCode=1}}
