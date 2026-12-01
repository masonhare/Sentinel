const {mkdirSync,copyFileSync,writeFileSync,cpSync,rmSync}=require('node:fs');
const {join}=require('node:path');
const {spawnSync}=require('node:child_process');
const {readFileSync}=require('node:fs');
const version=JSON.parse(readFileSync(join(__dirname,'package.json'),'utf8')).version;
const release=JSON.parse(readFileSync(join(__dirname,'../cmd/sentinel-portal/release.json'),'utf8'));
if(release.version!==version||release.tag!==version)throw new Error('Release notes, app version and Git tag must match.');
const root=join(__dirname,'..');const target=join(__dirname,'resources');mkdirSync(target,{recursive:true});
const web=spawnSync(process.platform==='win32'?'cmd.exe':'npm',process.platform==='win32'?['/d','/c','npm run build']:['run','build'],{cwd:join(root,'frontend'),stdio:'inherit',windowsHide:true});
if(web.error)throw web.error;if(web.status!==0)process.exit(web.status||1);
const bundledWeb=join(target,'frontend');
// Replace only this generated directory so old hashed assets never accumulate.
if(bundledWeb!==join(__dirname,'resources','frontend'))throw new Error('Unexpected frontend output path.');
rmSync(bundledWeb,{recursive:true,force:true});
cpSync(join(root,'frontend','dist'),bundledWeb,{recursive:true});
const result=spawnSync('go',['build','-trimpath','-ldflags=-s -w','-o',join(target,process.platform==='win32'?'sentinel-collector.exe':'sentinel-collector'),'./cmd/sentinel-collector'],{cwd:root,stdio:'inherit',windowsHide:true});
if(result.error)throw result.error;if(result.status!==0)process.exit(result.status||1);
for(const name of ['start-live-capture.ps1','LiveCapture.psm1'])copyFileSync(join(root,'scripts',name),join(target,name));
console.log('Built the collector and capture helpers. No server, database, certificate or email credential is packaged.');
import('../scripts/client-deployment.mjs').then(({installerDeployment})=>{
 const profile=installerDeployment(root);const {serverOrigin}=require('./lib/config.cjs');
 writeFileSync(join(target,'deployment.json'),JSON.stringify({server:serverOrigin(profile.server),mode:profile.mode==='demo'?'demo':'live'},null,2));
 console.log('Included configured server connection. Desktop users go directly to sign-in.');
}).catch(error=>{console.error(error.message);process.exitCode=1;});
