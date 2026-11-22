import {createHash} from 'node:crypto';
import {existsSync,readFileSync,writeFileSync} from 'node:fs';
import {dirname,join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawnSync} from 'node:child_process';

const root=resolve(dirname(fileURLToPath(import.meta.url)),'..');
export function parseBuildOptions(args){
 const options={installerOnly:false,reinstall:false,help:false};
 for(const arg of args){
  if(arg==='--installer-only')options.installerOnly=true;
  else if(arg==='--reinstall')options.reinstall=true;
  else if(arg==='--help')options.help=true;
  else throw new Error('Unknown build option: '+arg);
 }
 return options;
}
export function validateRelease(directory){
 const {version}=JSON.parse(readFileSync(join(directory,'desktop/package.json'),'utf8'));
 const notes=JSON.parse(readFileSync(join(directory,'cmd/sentinel-portal/release.json'),'utf8'));
 if(notes.version!==version||notes.tag!==version||!/^\d+\.\d+\.\d+$/.test(version))throw new Error('Desktop version, release notes and Git tag must use the same release number.');
 if(!notes.groups?.length||notes.groups.some(group=>!group.title||!group.items?.length))throw new Error('Release notes need titled groups and change descriptions.');
}
const hash=value=>createHash('sha256').update(value).digest('hex');
export function dependencyFingerprint(directory,runtime=`${process.platform}:${process.arch}:node${process.versions.node.split('.')[0]}`){
 return hash(runtime+'\n'+readFileSync(join(directory,'package.json'),'utf8')+'\n'+readFileSync(join(directory,'package-lock.json'),'utf8'));
}
export function dependenciesReady(directory,probes,runtime){
 try{
  const stamp=JSON.parse(readFileSync(join(directory,'node_modules','.sentinel-install.json'),'utf8'));
  return stamp.input===dependencyFingerprint(directory,runtime)&&stamp.installed===hash(readFileSync(join(directory,'node_modules','.package-lock.json')))&&probes.every(p=>existsSync(join(directory,p)));
 }catch{return false;}
}
export function recordDependencies(directory,runtime){
 writeFileSync(join(directory,'node_modules','.sentinel-install.json'),JSON.stringify({input:dependencyFingerprint(directory,runtime),installed:hash(readFileSync(join(directory,'node_modules','.package-lock.json')))}));
}
function npm(args,cwd){
 const started=Date.now();
 const result=spawnSync(process.platform==='win32'?'cmd.exe':'npm',process.platform==='win32'?['/d','/c','npm',...args]:args,{cwd,stdio:'inherit',windowsHide:true});
 if(result.error)throw result.error;
 if(result.status!==0)throw new Error(`npm ${args.join(' ')} failed (${result.status}).`);
 console.log(`Finished ${args.join(' ')} in ${((Date.now()-started)/1000).toFixed(1)}s.`);
}
export function main(args=process.argv.slice(2)){
 const options=parseBuildOptions(args);
 if(options.help){console.log('Build Sentinel Setup: .\\build-desktop.cmd [--installer-only] [--reinstall]\nCreates the compressed Windows installer for distribution.\n--installer-only: repackage an existing dist/win-unpacked build after installer-only changes.\n--reinstall: reinstall locked build dependencies.');return;}
 if(process.platform!=='win32')throw new Error('Build the Windows desktop installer on Windows.');
 validateRelease(root);
 const started=Date.now();
 for(const [folder,probes] of [['frontend',['node_modules/vite/bin/vite.js','node_modules/typescript/bin/tsc']],['desktop',['node_modules/electron-builder/out/cli/cli.js','node_modules/electron/dist/electron.exe']]]){
  const directory=join(root,folder);
  if(!options.reinstall&&dependenciesReady(directory,probes))console.log(`Reusing ${folder} dependencies (lockfile unchanged).`);
  else {console.log(`Preparing ${folder} build dependencies...`);npm(['ci'],directory);recordDependencies(directory);}
 }
 if(options.installerOnly&&!existsSync(join(root,'desktop/dist/win-unpacked/Sentinel.exe')))throw new Error('No unpacked app exists. Run .\\build-desktop.cmd once before --installer-only.');
 npm(['run',options.installerOnly?'dist:installer':'dist'],join(root,'desktop'));
 const {version}=JSON.parse(readFileSync(join(root,'desktop/package.json'),'utf8'));
 console.log(`\nReady: ${join(root,'desktop/dist',`Sentinel Setup ${version}.exe`)}\nTotal build time: ${((Date.now()-started)/1000).toFixed(1)}s.`);
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url))try{main();}catch(error){console.error(error.message);process.exitCode=1;}
