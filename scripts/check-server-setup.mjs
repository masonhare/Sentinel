import {mkdtempSync,mkdirSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawn} from 'node:child_process';
import {startSetupServer} from './server-setup.mjs';
const root=fileURLToPath(new URL('../',import.meta.url)),parent=join(root,'.sentinel/shared/checks');mkdirSync(parent,{recursive:true});const directory=mkdtempSync(join(parent,'server-setup-'));
const setup=await startSetupServer(directory,{env:{},emailWriter:async(root,input)=>{const dir=join(root,'.sentinel/shared/email');mkdirSync(dir,{recursive:true});writeFileSync(join(dir,'sender.json'),JSON.stringify({address:input.address,secret:'fake-encrypted-password'}));writeFileSync(join(dir,'sender.key'),'fake-key');}});setup.done.catch(()=>{});
const env={...process.env,SENTINEL_SETUP_TEST_URL:setup.url,SENTINEL_TEST_DIR:directory};delete env.ELECTRON_RUN_AS_NODE;
const child=spawn(resolve(root,'desktop/node_modules/electron/dist/electron.exe'),[join(root,'desktop/test/server-setup-smoke.cjs')],{env,stdio:'inherit',windowsHide:true});
try{const code=await new Promise((resolve,reject)=>{child.once('exit',resolve);child.once('error',reject);});if(code!==0)throw new Error('Server setup UI check failed.');console.log('Setup UI verification files: '+directory);}finally{setup.close();}
