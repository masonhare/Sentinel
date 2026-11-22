import {createServer} from 'node:https';import {readFileSync,mkdirSync,mkdtempSync,existsSync,openSync,closeSync} from 'node:fs';import {join} from 'node:path';import {fileURLToPath} from 'node:url';import {lookup} from 'node:dns/promises';
import {startProcess,stopProcesses,assertLANPortFree} from './start-dev.mjs';import {privateIPv4} from './desktop-lan.mjs';
const root=fileURLToPath(new URL('../',import.meta.url)),hostname=JSON.parse(readFileSync(join(root,'.sentinel/shared/config/public-https.json'),'utf8')).hostname,address=(await lookup(hostname)).address;if(!privateIPv4(address))throw new Error('Trusted private LAN test hostname required.');
await assertLANPortFree(address,19443);const parent=join(root,'.sentinel/shared/checks');mkdirSync(parent,{recursive:true});const directory=mkdtempSync(join(parent,'startup-client-')),profile=join(directory,'profile');mkdirSync(profile);
const pem=readFileSync(join(root,'.sentinel/shared/https/certificates/portal.pem'));
const server=createServer({key:pem,cert:pem},(req,res)=>{
 if(req.url==='/api/portal'){res.writeHead(existsSync(join(profile,'server-ready'))?200:503,{'Content-Type':'application/json','Cache-Control':'no-store'});res.end(JSON.stringify({enabled:existsSync(join(profile,'server-ready')),collectionMode:'demo'}));}
 else if(req.url==='/'){res.writeHead(200,{'Content-Type':'text/html'});res.end('<!doctype html><html><body><h1>Test sign-in screen</h1></body></html>');}
 else{res.writeHead(404,{'Content-Type':'application/json'});res.end('{}');}
});await new Promise(resolve=>server.listen(19443,address,resolve));
const env={...process.env,SENTINEL_TEST_DIR:profile,SENTINEL_TEST_SERVER:`https://${hostname}:19443`};delete env.ELECTRON_RUN_AS_NODE;const children=[],log=join(directory,'native.log'),fd=openSync(log,'a');let child;
try{child=startProcess(join(root,'desktop/node_modules/electron/dist/electron.exe'),[join(root,'desktop/test/startup-smoke.cjs')],{env,cwd:root,stdio:['ignore',fd,fd]},children);}finally{closeSync(fd);}
try{await child.result;const output=readFileSync(log,'utf8');console.log(output.split('\n').filter(line=>/^PASS:|^FAIL:/.test(line)).join('\n'));if(!output.includes('PASS: startup'))throw new Error('Startup check failed; see '+log);console.log('Startup verification files: '+directory);}finally{await stopProcesses(children,500);server.closeAllConnections();await new Promise(resolve=>server.close(resolve));}
