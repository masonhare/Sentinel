const {test}=require('node:test');
const assert=require('node:assert/strict');
const {mkdtempSync,writeFileSync,rmSync,existsSync,readdirSync}=require('node:fs');
const {join}=require('node:path');
const {homedir,tmpdir}=require('node:os');
const {spawnSync}=require('node:child_process');

const cache=join(homedir(),'AppData/Local/electron-builder/Cache/nsis-3.0.4.1');
const compiler=process.env.SENTINEL_MAKENSIS||(existsSync(cache)
 ?readdirSync(cache).map(name=>join(cache,name,'Bin/makensis.exe')).find(existsSync):undefined);
const quote=value=>value.replaceAll('$','$$').replaceAll('"','$\\"');

test('native installer separates per-user destinations and checks write access before extraction',
 {skip:process.platform!=='win32'||!compiler},()=>{
 const dir=mkdtempSync(join(tmpdir(),'sentinel-install-directory-'));
 try{
  const exe=join(dir,'check.exe');
  const script=join(dir,'check.nsi');
  const blocked=join(dir,'existing-file');writeFileSync(blocked,'keep');
  writeFileSync(script,`Unicode true
RequestExecutionLevel user
SilentInstall silent
OutFile "${quote(exe)}"
!define APP_FILENAME "Sentinel"
Var installMode
!include "${quote(join(__dirname,'../installer/install-directory.nsh'))}"
!insertmacro SentinelDirectoryFunctions
Section
  StrCpy $installMode "CurrentUser"
  StrCpy $INSTDIR "$PROGRAMFILES64\\Sentinel"
  Call SentinelNormalizeInstallDirectory
  StrCmp $INSTDIR "$LOCALAPPDATA\\Programs\\Sentinel" +3
  SetErrorLevel 10
  Quit
  StrCpy $INSTDIR "$PROGRAMFILES32\\Sentinel"
  Call SentinelNormalizeInstallDirectory
  StrCmp $INSTDIR "$LOCALAPPDATA\\Programs\\Sentinel" +3
  SetErrorLevel 11
  Quit
  StrCpy $installMode "all"
  StrCpy $INSTDIR "$PROGRAMFILES64\\Sentinel"
  Call SentinelNormalizeInstallDirectory
  StrCmp $INSTDIR "$PROGRAMFILES64\\Sentinel" +3
  SetErrorLevel 12
  Quit
  StrCpy $installMode "CurrentUser"
  StrCpy $INSTDIR "${quote(join(dir,'custom'))}"
  Call SentinelNormalizeInstallDirectory
  StrCmp $INSTDIR "${quote(join(dir,'custom'))}" +3
  SetErrorLevel 13
  Quit
  Call SentinelCheckInstallDirectory
  StrCmp $SentinelDirectoryWritable "yes" +3
  SetErrorLevel 14
  Quit
  StrCpy $INSTDIR "${quote(blocked)}"
  Call SentinelCheckInstallDirectory
  StrCmp $SentinelDirectoryWritable "no" +3
  SetErrorLevel 15
  Quit
  SetErrorLevel 0
SectionEnd
`);
  const build=spawnSync(compiler,['/V2',script],{encoding:'utf8',windowsHide:true});
  assert.equal(build.status,0,String(build.error||'')+build.stdout+build.stderr);
  const run=spawnSync(exe,[],{windowsHide:true,timeout:15000});
  assert.equal(run.status,0,`Native directory check failed: ${run.error||run.status}`);
  assert.deepEqual(readdirSync(join(dir,'custom')),[],'write probe must be removed');
 }finally{rmSync(dir,{recursive:true,force:true});}
});
