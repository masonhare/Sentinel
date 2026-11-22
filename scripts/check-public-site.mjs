import {resolveLAN} from './desktop-lan.mjs';
import {mkdtempSync,mkdirSync,readFileSync,writeFileSync,openSync,closeSync} from 'node:fs';import {join} from 'node:path';import {fileURLToPath} from 'node:url';import {startProcess,stopProcesses,waitForHTTP,assertPortFree} from './start-dev.mjs';
const root=fileURLToPath(new URL('../',import.meta.url)),hostname=JSON.parse(readFileSync(join(root,'.sentinel/shared/config/public-https.json'),'utf8')).hostname;
const address=resolveLAN({lanPort:18444}).lanAddress?.split(':')[0];if(!address)throw new Error('Active private LAN required.');
await assertPortFree(18084);await assertPortFree(18444);const parent=join(root,'.sentinel/shared/checks');mkdirSync(parent,{recursive:true});const directory=mkdtempSync(join(parent,'public-site-')),children=[],env={...process.env};delete env.ELECTRON_RUN_AS_NODE;for(const key of Object.keys(env))if(key.startsWith('SENTINEL_'))delete env[key];
function run(name,command,args,extra={}){const fd=openSync(join(directory,name+'.log'),'a');try{return startProcess(command,args,{cwd:root,env:{...env,...extra},stdio:['ignore',fd,fd]},children);}finally{closeSync(fd);}}
try{
 const binary=join(directory,'portal.exe');if((await run('build','go',['build','-o',binary,'./cmd/sentinel-portal']).result).code!==0)throw new Error('Test portal build failed.');
 const installer=join(directory,'test-installer.exe');writeFileSync(installer,'fake Windows installer for route verification');const data=join(directory,'portal'),pem=join(root,'.sentinel/shared/https/certificates/portal.pem');
 const backend=run('server',binary,['--listen','127.0.0.1:18084','--lan-listen',address+':18444','--portal-hostname',hostname,'--tls-cert',pem,'--tls-key',pem,'--data-dir',data,'--static-dir',join(root,'frontend/dist'),'--email-sender-dir',join(directory,'empty-sender'),'--desktop-mode','demo','--demo-accounts','--windows-installer',installer]);
 await waitForHTTP('http://127.0.0.1:18084/api/portal',[backend],new AbortController().signal);
 const driver=run('browser',join(root,'desktop/node_modules/electron/dist/electron.exe'),[join(root,'desktop/test/public-site-smoke.cjs')],{SENTINEL_TEST_DIR:join(directory,'client'),SENTINEL_TEST_LAN_ADDRESS:address,SENTINEL_TEST_SERVER:`https://${hostname}:18444`,SENTINEL_TEST_ACCOUNTS:join(data,'demo-accounts.json')});
 const result=await driver.result,log=readFileSync(join(directory,'browser.log'),'utf8');console.log(log.split('\n').filter(line=>/^PASS:|^FAIL:/.test(line)).join('\n'));if(result.code!==0||!log.includes('PASS: browser'))throw new Error('Public-site check failed: '+join(directory,'browser.log'));console.log('Public-site verification files: '+directory);
}finally{await stopProcesses(children,500);}
