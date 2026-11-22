const {test}=require('node:test');
const assert=require('node:assert/strict');
const {mkdtempSync,mkdirSync,writeFileSync,rmSync}=require('node:fs');
const {join}=require('node:path');
const {tmpdir}=require('node:os');
const {spawnSync}=require('node:child_process');
const windows=process.platform==='win32';
const powershell=join(process.env.SystemRoot||'C:\\Windows','System32','WindowsPowerShell','v1.0','powershell.exe');
const script=join(__dirname,'../installer/check-capture.ps1');
test('requirements distinguish missing capture tool, missing driver and unusable capture',{skip:!windows},()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-requirements-'));
 try{
  const run=()=>spawnSync(powershell,['-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-File',script,'-ProgramFilesRoot',dir,'-WindowsRoot',dir],{windowsHide:true});
  assert.equal(run().status,1);
  mkdirSync(join(dir,'Wireshark'));writeFileSync(join(dir,'Wireshark/dumpcap.exe'),'not an executable');
  assert.equal(run().status,2);
  mkdirSync(join(dir,'System32/drivers'),{recursive:true});mkdirSync(join(dir,'System32/Npcap'),{recursive:true});
  writeFileSync(join(dir,'System32/drivers/npcap.sys'),'');writeFileSync(join(dir,'System32/Npcap/wpcap.dll'),'');
  assert.equal(run().status,3);
 }finally{rmSync(dir,{recursive:true,force:true});}
});
test('downloaded installers must have valid publisher signatures',{skip:!windows},()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-installer-signature-'));
 try{
  const selected=join(dir,'wireshark.exe');writeFileSync(selected,'unsigned executable');
  const result=spawnSync(powershell,['-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-File',join(__dirname,'../installer/check-capture-installer.ps1')],{windowsHide:true,env:{...process.env,SENTINEL_CAPTURE_INSTALLER:selected}});
  assert.equal(result.status,1);
 }finally{rmSync(dir,{recursive:true,force:true});}
});
