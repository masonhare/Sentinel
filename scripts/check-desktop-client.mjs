// Isolated native-client verification using an existing trusted LAN certificate.
// Does not update DNS, send email or touch any live/demo account database.
import {mkdtempSync,mkdirSync,openSync,closeSync,readFileSync,existsSync,writeFileSync} from 'node:fs';
import {resolve,join,dirname} from 'node:path';
import {fileURLToPath} from 'node:url';
import {lookup} from 'node:dns/promises';
import {startProcess,stopProcesses,waitForHTTP,assertPortFree} from './start-dev.mjs';
import {privateIPv4,resolveLAN} from './desktop-lan.mjs';
const root=resolve(dirname(fileURLToPath(import.meta.url)),'..');
const config=JSON.parse(readFileSync(join(root,'.sentinel/shared/config/public-https.json'),'utf8'));
const defaultStartup=process.argv.includes('--default-startup');
const host=config.hostname;const address=defaultStartup?resolveLAN({lanPort:18443}).lanAddress?.split(':')[0]:(await lookup(host)).address;
if(!privateIPv4(address))throw new Error('Native verification requires the hostname to resolve to this computer’s private LAN address.');
const cert=join(root,'.sentinel/shared/https/certificates/portal.pem');if(!existsSync(cert))throw new Error('Configure trusted LAN HTTPS before native integration verification.');
const checks=join(root,'.sentinel/shared/checks');mkdirSync(checks,{recursive:true});
const directory=mkdtempSync(join(checks,'desktop-client-'));const clients=[];const controller=new AbortController();
const handoff=process.argv.includes('--legacy-handoff');const legacy=join(directory,'legacy');
const env={...process.env};delete env.ELECTRON_RUN_AS_NODE;for(const key of Object.keys(env))if(key.startsWith('SENTINEL_'))delete env[key];
function run(name,command,args,extraEnv={}){const fd=openSync(join(directory,name+'.log'),'a');try{return startProcess(command,args,{cwd:root,env:{...env,...extraEnv},stdio:['ignore',fd,fd]},clients);}finally{closeSync(fd);}}
try{
 await assertPortFree(18083);await assertPortFree(18443);
 const binary=join(directory,'test-server.exe');
 const build=run('build','go',['build','-o',binary,'./cmd/sentinel-portal']);if((await build.result).code!==0)throw new Error('Test server build failed.');
 const data=join(directory,'portal');mkdirSync(data);
 const server=run('server',binary,['--listen','127.0.0.1:18083','--lan-listen',address+':18443','--portal-hostname',host,'--tls-cert',cert,'--tls-key',cert,'--data-dir',data,'--static-dir',join(root,'frontend/dist'),'--email-sender-dir',join(directory,'empty-sender'),'--desktop-mode','demo','--demo-accounts',...(handoff?['--legacy-collector-directory',legacy]:[])]);
 await waitForHTTP('http://127.0.0.1:18083/api/portal',[server],controller.signal);
 if(handoff){
  const origin='http://127.0.0.1:18083';const account=JSON.parse(readFileSync(join(data,'demo-accounts.json'),'utf8'))[0];
  const login=await fetch(origin+'/api/portal/login',{method:'POST',headers:{Origin:origin,'Content-Type':'application/json'},body:JSON.stringify(account)});
  if(!login.ok)throw new Error('Legacy fixture login failed.');
  const auth=await login.json();const headers={Origin:origin,'Content-Type':'application/json',Cookie:login.headers.get('set-cookie').split(';')[0],'X-Sentinel-CSRF':auth.csrf};
  const spaces=await(await fetch(origin+'/api/portal/workspaces',{headers})).json();const own=spaces.find(w=>w.role==='owner');headers['X-Sentinel-Workspace']=own.id;
  const paired=await(await fetch(origin+'/api/portal/client-collector',{method:'POST',headers,body:'{}'})).json();if(!paired.credential)throw new Error('Legacy fixture pairing failed.');
  mkdirSync(legacy);writeFileSync(join(legacy,'collector-key.txt'),paired.credential);
  const old=run('old-collector',join(root,'desktop/resources/sentinel-collector.exe'),['--portal',origin,'--database',join(legacy,'collector.db'),'--credential-file',join(legacy,'collector-key.txt'),'--demo-seed']);
  const deadline=Date.now()+30000;let synced=false;
  while(Date.now()<deadline){const spaces=await(await fetch(origin+'/api/portal/workspaces',{headers})).json();if(spaces.find(w=>w.id===own.id)?.collectionStatus==='Live collection connected'){synced=true;break;}await new Promise(resolve=>setTimeout(resolve,250));}
  await stopProcesses([old],100);if(!synced)throw new Error('Old collector did not synchronize the fixture.');
 }
 const client=run('client',join(root,'desktop/node_modules/electron/dist/electron.exe'),[join(root,'desktop/test',defaultStartup?'default-startup-smoke.cjs':'smoke.cjs')],{SENTINEL_TEST_SERVER:`https://${host}:18443`,SENTINEL_TEST_DIR:join(directory,'client'),SENTINEL_TEST_ACCOUNTS:join(data,'demo-accounts.json'),...(defaultStartup?{SENTINEL_TEST_LAN_ADDRESS:address}:{}),...(handoff?{SENTINEL_TEST_LEGACY_DIRECTORY:legacy}:{})});
 const timeout=setTimeout(()=>controller.abort(),100000);
 const result=await Promise.race([client.result,new Promise((_,reject)=>controller.signal.addEventListener('abort',()=>reject(new Error('Native verification timed out.')),{once:true}))]);clearTimeout(timeout);
 const log=readFileSync(join(directory,'client.log'),'utf8');
 console.log(log.split('\n').filter(line=>line.startsWith('PASS:')||line.startsWith('FAIL:')).join('\n'));
 if(result.error)throw result.error;
 if(result.code!==0||!log.includes(defaultStartup?'PASS: regular launch':'PASS: native sign-in'))throw new Error('Native verification failed; inspect '+join(directory,'client.log'));
 console.log('Verification files: '+directory);
}finally{controller.abort();await stopProcesses(clients,500);}
