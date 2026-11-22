const {readFileSync,statSync,unlinkSync}=require('node:fs');
const {execFile}=require('node:child_process');
const {promisify}=require('node:util');
const execute=promisify(execFile);
async function windowsProcess(pid){
 const script=`$entry=Get-CimInstance Win32_Process -Filter 'ProcessId = ${pid}' -ErrorAction Stop; if($null -eq $entry){'null'}else{@{name=$entry.Name;created=$entry.CreationDate.ToUniversalTime().ToString('o')}|ConvertTo-Json -Compress}`;
 const result=await execute('powershell.exe',['-NoProfile','-NonInteractive','-Command',script],{windowsHide:true,timeout:10000});
 return JSON.parse(result.stdout.trim());
}
// A PID alone is not ownership: Windows can reuse a stopped collector's PID
// for Chrome or any other process. Never terminate a process to reclaim a lock.
async function recoverCollectorLock(path,{probe=pid=>process.kill(pid,0),inspect=windowsProcess,platform=process.platform}={}){
 let raw,stamp;try{raw=readFileSync(path,'utf8');stamp=statSync(path).mtimeMs;}catch(error){if(error.code==='ENOENT')return;throw error;}
 const pid=Number(raw.trim());if(!Number.isSafeInteger(pid)||pid<=0)throw new Error('The saved collection marker is invalid. Your history has not been changed.');
 let stale=false;
 try{probe(pid);}catch(error){if(error.code==='ESRCH')stale=true;else throw new Error('Cannot verify the collection process. Close other Sentinel instances and try again.');}
 if(!stale&&platform==='win32'){
  let owner;try{owner=await inspect(pid);}catch{throw new Error('Cannot verify the collection process. Close other Sentinel instances and try again.');}
  if(owner===null)stale=true;
  else if(typeof owner.name==='string'&&owner.name){
   stale=owner.name.toLowerCase()!=='sentinel-collector.exe'||(Number.isFinite(Date.parse(owner.created))&&Date.parse(owner.created)>stamp+1000);
  }
 }
 if(!stale)throw new Error('Another Sentinel instance is using this collection. Close it, then try again. Your saved history has not been changed.');
 try{
  if(readFileSync(path,'utf8')!==raw||statSync(path).mtimeMs!==stamp)throw new Error('Collection state changed while checking it. Please try again.');
  unlinkSync(path);
 }catch(error){if(error.code!=='ENOENT')throw error;}
}
module.exports={recoverCollectorLock};
