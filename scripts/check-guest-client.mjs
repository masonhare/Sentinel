import {mkdtempSync,mkdirSync,openSync,closeSync,readFileSync} from 'node:fs';import {resolve,join,dirname} from 'node:path';import {fileURLToPath} from 'node:url';
import {startProcess,stopProcesses} from './start-dev.mjs';
const root=resolve(dirname(fileURLToPath(import.meta.url)),'..');const parent=join(root,'.sentinel/shared/checks');mkdirSync(parent,{recursive:true});const directory=mkdtempSync(join(parent,'guest-client-'));
const env={...process.env};delete env.ELECTRON_RUN_AS_NODE;
const children=[];
try{for(const restart of [false,true]){
 const log=join(directory,restart?'restart.log':'first.log');const fd=openSync(log,'a');let child;
 try{child=startProcess(join(root,'desktop/node_modules/electron/dist/electron.exe'),[join(root,'desktop/test/guest-smoke.cjs')],{cwd:root,env:{...env,SENTINEL_TEST_DIR:join(directory,'profile'),...(restart?{SENTINEL_GUEST_RESTART:'1'}:{})},stdio:['ignore',fd,fd]},children);}finally{closeSync(fd);}
 const timeout=setTimeout(()=>{void stopProcesses([child],0);},90000);const result=await child.result;clearTimeout(timeout);const output=readFileSync(log,'utf8');console.log(output.split('\n').filter(line=>/^PASS:|^FAIL:/.test(line)).join('\n'));
 if(result.code!==0||!output.includes('PASS: account-free'))throw new Error('Guest verification failed; inspect '+log);
}console.log('Guest verification files: '+directory);}finally{await stopProcesses(children,500);}
