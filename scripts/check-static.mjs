// Pinned development tools; application dependencies and operator data are untouched.
import {spawnSync} from 'node:child_process';
import {existsSync,mkdirSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';

const root=resolve(import.meta.dirname,'..');
const tools=[['errcheck','github.com/kisielk/errcheck@v1.30.0',['-ignoretests','./...']],['revive','github.com/mgechev/revive@v1.17.1',['-config','revive.toml','-exclude','**/*_test.go','./...']]];
export function main(args=process.argv.slice(2)){
 if(args.some(arg=>arg!=='--install-tools'))throw new Error('Only --install-tools is supported');
 const bin=join(root,'.sentinel','tools');mkdirSync(bin,{recursive:true});
 const run=(command,values,env=process.env)=>{
  const result=spawnSync(command,values,{cwd:root,env,windowsHide:true,encoding:'utf8',timeout:300000,maxBuffer:4*1024*1024});
  if(result.stdout)process.stdout.write(result.stdout);if(result.stderr)process.stderr.write(result.stderr);
  if(result.error||result.status!==0)throw new Error(`${command} failed${result.error?': '+result.error.message:''}`);
 };
 for(const [name,module,values]of tools){
  const binary=join(bin,name+(process.platform==='win32'?'.exe':''));
  if(args.includes('--install-tools'))run('go',['install',module],{...process.env,GOBIN:bin});
  if(!existsSync(binary))throw new Error('Prepare pinned checkers: node scripts/check-static.mjs --install-tools');
  console.log(`Checking ${module}`);run(binary,values);
 }
 console.log('ERROR-RETURN AND EXPORTED-COMMENT CHECKS PASSED');
}
if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){try{main()}catch(error){console.error(error.message);process.exitCode=1}}
