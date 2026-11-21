import {createRun} from './runtime-paths.mjs';
// Live feature verifier: no presentation seeding, no user database modifications.
import {spawn} from 'node:child_process';
import {createServer} from 'node:http';
import {mkdirSync,writeFileSync} from 'node:fs';
import {resolve,join} from 'node:path';
import {setTimeout as sleep} from 'node:timers/promises';
const root=resolve(import.meta.dirname,'..');
const capture=process.argv.includes('--capture');
const out=createRun(root,'checks','live-check');mkdirSync(out,{recursive:true});
const cleanEnvironment={...process.env};for(const key of Object.keys(cleanEnvironment))if(key.startsWith('SENTINEL_'))delete cleanEnvironment[key];delete cleanEnvironment.GOOS;delete cleanEnvironment.GOARCH;
const result={checkedAt:new Date().toISOString(),automated:false,physicalLoopbackCapture:'not requested',wholeNetworkCaptureVerified:false,steps:[]};
async function run(command,args,env=cleanEnvironment,timeout=300000){
 console.log(`Checking ${command} ${args.join(' ')}`);
 const p=spawn(command,args,{cwd:root,env,windowsHide:true,stdio:['ignore','pipe','pipe']});let output='';p.stdout.on('data',d=>output+=d);p.stderr.on('data',d=>output+=d);
 const timer=setTimeout(()=>p.kill(),timeout);let code;
 try{code=await new Promise((res,rej)=>{p.once('error',rej);p.once('exit',res)})}finally{clearTimeout(timer)}
 writeFileSync(join(out,`step-${result.steps.length}.log`),output);result.steps.push({command,args,passed:code===0});if(code!==0)throw Error(output||`${command} failed`);return output;
}
try{
 await run('go',['test','-count=1','-timeout','5m','./internal/...','./cmd/...']);
 await run(process.execPath,['--test','scripts/device-inventory.test.mjs','scripts/learning-devices.test.mjs','scripts/start-dev.test.mjs']);
 for(const command of [['run','lint'],['test','--','--run'],['run','build']]){
  if(process.platform==='win32')await run('cmd.exe',['/d','/c','npm','--prefix','frontend',...command]);
  else await run('npm',['--prefix','frontend',...command]);
 }
 result.automated=true;
 if(capture){
  const dumpcap=process.env.SENTINEL_TEST_DUMPCAP||(process.platform==='win32'?join(process.env.ProgramFiles||'C:\\Program Files','Wireshark','dumpcap.exe'):'dumpcap');
  const listing=await run(dumpcap,['-D']);
  const line=listing.split(/\r?\n/).find(s=>process.platform==='win32'?s.includes('NPF_Loopback'):/^\d+\. lo\b/.test(s));
  if(!line)throw Error('Loopback capture interface unavailable. Automated results are retained.');
  const iface=line.match(/^(\d+)\./)[1];
  const server=createServer((_req,res)=>{res.end('Sentinel controlled loopback verification')});
  await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
  try{
   const port=server.address().port;const file=join(out,'loopback.pcap');
   const recording=run(dumpcap,['-i',iface,'-F','pcap','-f',`tcp port ${port}`,'-a','duration:4','-w',file],cleanEnvironment,15000).then(output=>({output}),error=>({error}));
   for(let i=0;i<16;i++){await sleep(150);const response=await fetch(`http://127.0.0.1:${port}/`,{headers:{Connection:'close'}});await response.text()}
   const recorded=await recording;if(recorded.error)throw recorded.error;
   const stats=recorded.output.match(/Packets received\/dropped on interface[^:]*:\s*(\d+)\/(\d+)/);
   if(stats)result.captureFinalCounters={received:Number(stats[1]),dropped:Number(stats[2]),source:'dumpcap final capture-handle statistics'};
   await run('go',['test','-count=1','-run','^TestPhysicalLoopbackCapture$','-v','./internal/collect'],{...cleanEnvironment,SENTINEL_TEST_PCAP:file});
   result.physicalLoopbackCapture='passed';
  }finally{server.closeAllConnections();await new Promise(resolve=>server.close(resolve))}
 }
 console.log('Live verification passed. Physical loopback:',result.physicalLoopbackCapture);
}catch(error){result.error=String(error);console.error(result.error);process.exitCode=1}
finally{writeFileSync(join(out,'result.json'),JSON.stringify(result,null,2));console.log('Report:',join(out,'result.json'))}
