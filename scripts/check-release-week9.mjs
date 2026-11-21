import {createRun} from './runtime-paths.mjs';
// Final-demo verification extends the existing cross-platform packaging suite.
import { spawnSync } from 'node:child_process';
import { mkdirSync,writeFileSync,existsSync } from 'node:fs';
import { resolve,join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { main as packaging } from './check-release-week8.mjs';
import { main as linuxLauncher } from './verify-linux-launcher.mjs';
import { main as staticAudit } from './check-static.mjs';

const root=resolve(import.meta.dirname,'..');
export function finalOptions(args){
 if(args.some(a=>!['--skip-docker','--live-capture'].includes(a)))throw new Error('Options: --skip-docker, --live-capture');
 return {skipDocker:args.includes('--skip-docker'),live:args.includes('--live-capture')};
}
export async function main(args=process.argv.slice(2)){
 const options=finalOptions(args);
 const output=createRun(root,'checks','release-week9');mkdirSync(output,{recursive:true});
 const report={startedAt:new Date().toISOString(),localChecksPassed:false,desktopVerified:false,liveCaptureTested:false,complete:false,distributionReady:false,limitations:[]};
 try{
  staticAudit([]);report.staticAuditPassed=true;
  const base=await packaging(options.skipDocker?['--skip-docker']:[]);report.packaging=base;
  report.localChecksPassed=true;
  if(!options.skipDocker) report.linuxLauncher=linuxLauncher();
  if(process.platform==='win32'){
   console.log('Checking shared portal, collector reset, restart, sign-out and one-workspace launch...');
   const result=spawnSync(process.execPath,['scripts/verify-desktop.mjs',...(options.live?['--live']:[])],{cwd:root,encoding:'utf8',windowsHide:true,timeout:180000,maxBuffer:4*1024*1024});
   writeFileSync(join(output,'desktop.log'),`${result.stdout||''}${result.stderr||''}`);
   if(result.error||result.status!==0)throw new Error(`Desktop process check failed: see ${join(output,'desktop.log')}`);
   report.desktopVerified=true;report.liveCaptureTested=options.live;
  }else report.limitations.push('Native Windows capture was not executed on this host.');
  const git=spawnSync('git',['status','--porcelain'],{cwd:root,encoding:'utf8',windowsHide:true});
  report.workingTreeClean=git.status===0&&!git.stdout.trim();
  report.projectLicensePresent=['LICENSE','LICENSE.md','LICENSE.txt','COPYING'].some(file=>existsSync(join(root,file)));
  if(!report.workingTreeClean)report.limitations.push('Working tree has uncommitted or untracked files; no user files were deleted or committed.');
  if(!report.projectLicensePresent)report.limitations.push('No project license file is present; the team must choose distribution terms before public release.');
  if(options.skipDocker)report.limitations.push('Docker packaging was explicitly skipped.');
  report.limitations.push('Linux simulation container checks and cross-builds do not establish a physical Linux/Pi capture test.');
  report.complete=base.complete&&(process.platform!=='win32'||report.desktopVerified);
  report.distributionReady=report.complete&&report.workingTreeClean&&report.projectLicensePresent;
  console.log(report.complete?'FINAL DEMO CHECKS PASSED':'LOCAL DEMO CHECKS PASSED; CONTAINER VERIFICATION INCOMPLETE');
  if(!report.distributionReady)console.log('Public-distribution gates remain; see limitations in the report.');
  return report;
 }catch(error){report.error=error.message;throw error;}
 finally{report.finishedAt=new Date().toISOString();writeFileSync(join(output,'release.json'),JSON.stringify(report,null,2));console.log(`Final report: ${join(output,'release.json')}`);}
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))main().catch(error=>{console.error(error.message);process.exitCode=1});
