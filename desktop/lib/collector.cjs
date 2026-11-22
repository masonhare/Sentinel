const {spawn,execFile}=require('node:child_process');
const {mkdirSync,openSync,closeSync,existsSync,readFileSync,unlinkSync}=require('node:fs');
const {join}=require('node:path');
const {promisify}=require('node:util');
const {randomBytes}=require('node:crypto');
const {recoverCollectorLock}=require('./collector-lock.cjs');
const execute=promisify(execFile);

class Collector {
 constructor(resources){this.resources=resources;this.child=null;this.identity='';this.lastError='';this.log='';this.generation=0;}
 status(){return {running:!!this.child?.pid&&this.child.exitCode===null&&this.ready===true&&!this.viewOnly,error:this.lastError};}
 async stop(){
  this.generation++;
  this.ready=false;
  const child=this.child;if(!child)return;this.child=null;
  if(child.exitCode!==null)return;
  const exited=new Promise(resolve=>child.once('exit',resolve));
  if(process.platform==='win32')await execute('taskkill.exe',['/PID',String(child.pid),'/T','/F'],{windowsHide:true}).catch(()=>{});
  else child.kill('SIGTERM');
  if(child.exitCode===null)await Promise.race([exited,new Promise(resolve=>setTimeout(resolve,4000))]);
  if(child.exitCode===null){this.child=child;throw new Error('Collection is still stopping. Please try again.');}
 }
 async start(options){
  const {identity,directory,server,mode,interface:adapter,guest=false,viewOnly:forceViewOnly=false,paused=false}=options;let {credential}=options;
  if(this.identity===identity&&this.child&&this.child.exitCode===null&&this.ready===true&&this.options?.viewOnly===options.viewOnly)return this.status();
  await this.stop();const generation=this.generation;mkdirSync(directory,{recursive:true});
  this.options={...options};
  const binary=join(this.resources,process.platform==='win32'?'sentinel-collector.exe':'sentinel-collector');
  if(!existsSync(binary))throw new Error('Collector missing. Reinstall Sentinel or build the desktop resources.');
  const database=join(directory,'collector.db');const lock=database+'.collector.lock';
  await recoverCollectorLock(lock);
  let viewOnly=forceViewOnly;
  const ready=join(directory,'guest-ready.json');
  const args=['--credential-stdin','--database',database];
  if(guest){
   this.guestToken=randomBytes(32).toString('hex');credential=this.guestToken;
   if(existsSync(ready))unlinkSync(ready);
   args.push('--guest','--guest-static',join(this.resources,'frontend'),'--guest-ready-file',ready);
  }else args.push('--portal',server);
  if(mode==='demo')args.push('--demo-seed');
  else{
   if(process.platform!=='win32'){if(!guest)throw new Error('Real capture in this desktop release requires Windows with Wireshark/Npcap.');viewOnly=true;}
   const dumpcap=join(process.env.ProgramFiles||'C:\\Program Files','Wireshark','dumpcap.exe');
   const params=['-NoProfile','-ExecutionPolicy','Bypass','-File',join(this.resources,'start-live-capture.ps1'),'-CheckOnly','-AsJson'];
   if(adapter)params.push('-Interface',adapter);
   let selected;
   if(!viewOnly){try{selected=JSON.parse((await execute('powershell.exe',params,{windowsHide:true,timeout:30000})).stdout);}catch{if(guest)viewOnly=true;else throw new Error('Cannot open network capture. Install Wireshark with Npcap and check capture permissions.');}}
   if(!viewOnly)args.push('--interface',selected.Device,'--dumpcap',dumpcap);
  }
  if(viewOnly)args.push('--guest-view-only');
  if(generation!==this.generation)throw new Error('Collector startup was cancelled.');
  this.viewOnly=viewOnly;
  this.log=join(directory,'collector.log');this.lastError=paused?'Collection is paused. Start collection from the Sentinel menu.':viewOnly?'Live capture is unavailable. Install Wireshark with Npcap to monitor traffic. Your saved guest history remains available.':'';this.identity=identity;
  const log=openSync(this.log,'a',0o600);
  // Service credentials (SMTP, DNS, cloud and AI) are never inherited by capture.
  const env={};for(const key of ['PATH','Path','SystemRoot','WINDIR','TEMP','TMP','ProgramFiles','LOCALAPPDATA','APPDATA','USERPROFILE'])if(process.env[key])env[key]=process.env[key];
  let child;
  try{child=spawn(binary,args,{windowsHide:true,env,stdio:['pipe',log,log]});}finally{closeSync(log);}
  this.child=child;
  child.stdin.on('error',()=>{});child.stdin.end(credential);
  child.on('error',()=>{this.lastError='The local collector could not start. Check its log.';});
  child.on('exit',code=>{if(this.child===child&&code!==0)this.lastError='The local collector stopped. Check capture permissions and its log.';});
  await new Promise(resolve=>setTimeout(resolve,1200));
  if(generation!==this.generation)throw new Error('Collector startup was cancelled.');
  if(child.exitCode!==null||!child.pid){if(guest&&!viewOnly)return this.start({identity,directory,server,credential,mode,interface:adapter,guest:true,viewOnly:true});throw new Error(this.lastError||'The collector stopped during startup. Check its log.');}
  if(guest){
   const deadline=Date.now()+30000;
   while(!existsSync(ready)){
    if(generation!==this.generation)throw new Error('Collector startup was cancelled.');
    if(Date.now()>deadline||child.exitCode!==null)throw new Error('The local guest workspace could not start. Check its log.');
    await new Promise(resolve=>setTimeout(resolve,100));
   }
   const url=new URL(JSON.parse(readFileSync(ready,'utf8')).url);
   if(url.protocol!=='http:'||url.hostname!=='127.0.0.1'||!url.port)throw new Error('Invalid guest workspace address.');
   this.guestURL=url.origin;
  }
  this.ready=true;return this.status();
 }
}
module.exports={Collector};
