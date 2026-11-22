const {mkdirSync,copyFileSync,writeFileSync,cpSync}=require('node:fs');
const {join}=require('node:path');
const {spawnSync}=require('node:child_process');
const root=join(__dirname,'..');const target=join(__dirname,'resources');mkdirSync(target,{recursive:true});
const web=spawnSync(process.platform==='win32'?'cmd.exe':'npm',process.platform==='win32'?['/d','/c','npm run build']:['run','build'],{cwd:join(root,'frontend'),stdio:'inherit',windowsHide:true});
if(web.error)throw web.error;if(web.status!==0)process.exit(web.status||1);
cpSync(join(root,'frontend','dist'),join(target,'frontend'),{recursive:true});
const result=spawnSync('go',['build','-trimpath','-o',join(target,process.platform==='win32'?'sentinel-collector.exe':'sentinel-collector'),'./cmd/sentinel-collector'],{cwd:root,stdio:'inherit',windowsHide:true});
if(result.error)throw result.error;if(result.status!==0)process.exit(result.status||1);
for(const name of ['start-live-capture.ps1','LiveCapture.psm1'])copyFileSync(join(root,'scripts',name),join(target,name));
console.log('Built the collector and capture helpers. No server, database, certificate or email credential is packaged.');
import('../scripts/client-deployment.mjs').then(({clientDeployment})=>{
 const profile=clientDeployment(root);const {serverOrigin}=require('./lib/config.cjs');
 writeFileSync(join(target,'deployment.json'),JSON.stringify({server:serverOrigin(profile.server),mode:profile.mode==='demo'?'demo':'live'},null,2));
 console.log('Included administrator-managed server connection. Desktop users go directly to sign-in.');
}).catch(error=>{console.error(error.message);process.exitCode=1;});
