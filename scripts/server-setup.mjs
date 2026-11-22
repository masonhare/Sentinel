// Operator-only, ephemeral loopback setup. Never included in the desktop client.
import {createServer} from 'node:http';
import {randomBytes,createCipheriv,createDecipheriv} from 'node:crypto';
import {readFileSync,writeFileSync,mkdirSync,existsSync} from 'node:fs';
import {join,dirname} from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawn} from 'node:child_process';
import {publicHTTPS} from './public-https.mjs';
const base=root=>join(root,'.sentinel','shared');
const defaultAI={endpoint:'https://generativelanguage.googleapis.com/v1beta/openai/chat/completions',model:'gemini-3.5-flash-lite'};
function read(path){try{return JSON.parse(readFileSync(path,'utf8').replace(/^\uFEFF/,''));}catch{return {};}}
function write(path,value){mkdirSync(dirname(path),{recursive:true});writeFileSync(path,JSON.stringify(value,null,2),{mode:0o600});}
export function loadAIEnvironment(root,env=process.env){
 const saved=read(join(base(root),'server','ai.json'));let apiKey='';
 if(saved.secret){try{const packed=Buffer.from(saved.secret,'base64'),key=readFileSync(join(base(root),'server','ai.key'));const decipher=createDecipheriv('aes-256-gcm',key,packed.subarray(0,12));decipher.setAuthTag(packed.subarray(12,28));apiKey=Buffer.concat([decipher.update(packed.subarray(28)),decipher.final()]).toString('utf8');}catch{}}
 return {SENTINEL_LLM_API_KEY:env.SENTINEL_LLM_API_KEY||apiKey,SENTINEL_LLM_ENDPOINT:env.SENTINEL_LLM_ENDPOINT||saved.endpoint||defaultAI.endpoint,SENTINEL_LLM_MODEL:env.SENTINEL_LLM_MODEL||saved.model||defaultAI.model,SENTINEL_LLM_TIMEOUT:env.SENTINEL_LLM_TIMEOUT||'20s'};
}
function validateAI(value){
 let endpoint;try{endpoint=new URL(value.endpoint);}catch{throw new Error('Enter the full HTTPS chat-completions endpoint.');}
 if(endpoint.protocol!=='https:'||endpoint.username||endpoint.password||endpoint.search||endpoint.hash)throw new Error('The AI endpoint must use HTTPS without credentials or a query.');
 if(!text(value.model)||!text(value.apiKey))throw new Error('Enter the provider model ID and API key.');
 return {endpoint:endpoint.href,model:value.model.trim(),apiKey:value.apiKey.trim()};
}
function text(value){return typeof value==='string'&&value.trim().length>0&&value.length<=4096&&!/[\r\n\0]/.test(value);}
export function saveAI(root,input){
 const saved=read(join(base(root),'server','ai.json'));
 const value=validateAI({...input,endpoint:input.endpoint??saved.endpoint??defaultAI.endpoint,model:input.model??saved.model??defaultAI.model}),directory=join(base(root),'server');mkdirSync(directory,{recursive:true});const path=join(directory,'ai.key');
 if(!existsSync(path))writeFileSync(path,randomBytes(32),{mode:0o600,flag:'wx'});
 const key=readFileSync(path),iv=randomBytes(12),cipher=createCipheriv('aes-256-gcm',key,iv),encrypted=Buffer.concat([cipher.update(value.apiKey,'utf8'),cipher.final()]);
 write(join(directory,'ai.json'),{endpoint:value.endpoint,model:value.model,secret:Buffer.concat([iv,cipher.getAuthTag(),encrypted]).toString('base64')});
}
export function serverReadiness(root,env=process.env){
 const sender=read(join(base(root),'email','sender.json'));const ai=loadAIEnvironment(root,env);
 let https=false,hostname='';try{const cfg=publicHTTPS(root);hostname=cfg?.hostname||'';https=!!cfg?.acceptACMETerms&&!!readFileSync(cfg.tokenFile,'utf8').trim();}catch{}
 let aiReady=false;try{validateAI({apiKey:ai.SENTINEL_LLM_API_KEY,endpoint:ai.SENTINEL_LLM_ENDPOINT,model:ai.SENTINEL_LLM_MODEL});aiReady=true;}catch{}
 const email=!!sender.secret&&existsSync(join(base(root),'email','sender.key'));
 // Older sender records omit address; the mail service uses this same default.
 return {email,ai:aiReady,https,ready:email&&aiReady&&https,sender:sender.address||(email?'sentinelnet.noreply@gmail.com':''),hostname,endpoint:ai.SENTINEL_LLM_ENDPOINT,model:ai.SENTINEL_LLM_MODEL};
}
async function configureEmail(root,input){
 if(!text(input.address)||!/^\S+@gmail\.com$/.test(input.address)||!text(input.password)||!/^[a-zA-Z]{16}$/.test(input.password.replace(/\s/g,'')))throw new Error('Enter a Gmail sender address and its 16-letter app password.');
 const child=spawn('go',['run','./cmd/sentinel-email-setup'],{cwd:root,windowsHide:true,env:{...process.env,SENTINEL_SENDER_ADDRESS:input.address.trim(),SENTINEL_SENDER_APP_PASSWORD:input.password.replace(/\s/g,'')},stdio:'ignore'});
 const code=await new Promise((resolve,reject)=>{child.once('error',()=>reject(new Error('Go could not run. Install the Go version in go.mod, then retry.')));child.once('exit',resolve);});
 if(code!==0)throw new Error('The sender could not be saved. Check the server tools and existing email configuration.');
}
export function saveHTTPS(root,input){
 const hostname=String(input.hostname||'').trim().toLowerCase();
 if(!/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.duckdns\.org$/.test(hostname))throw new Error('Enter the exact hostname registered in your DuckDNS account.');
 if(input.acceptTerms!==true)throw new Error('Accept the Let’s Encrypt Subscriber Agreement to obtain a certificate.');
 let old;try{old=publicHTTPS(root);}catch{}let tokenFile=old?.tokenFile;
 if(text(input.token)){
  if(!/^[a-fA-F0-9-]{20,100}$/.test(input.token.trim()))throw new Error('Enter your DuckDNS account token.');
  tokenFile=join(base(root),'https','duckdns-token.txt');mkdirSync(dirname(tokenFile),{recursive:true});writeFileSync(tokenFile,input.token.trim(),{mode:0o600});
 }
 if(!tokenFile||!existsSync(tokenFile)||!readFileSync(tokenFile,'utf8').trim())throw new Error('Enter the DuckDNS token for your registered hostname.');
 write(join(base(root),'config','public-https.json'),{hostname,tokenFile,acceptACMETerms:true});
 const launch=join(base(root),'config','desktop-launch.json');write(launch,{...read(launch),lanSharing:true});
}
export async function startSetupServer(root,{signal,env=process.env,emailWriter=configureEmail}={}){
 const token=randomBytes(32).toString('hex');let complete,fail,origin,busy=false;
 const done=new Promise((resolve,reject)=>{complete=resolve;fail=reject;});
 const server=createServer(async(req,res)=>{
  const send=(status,value)=>{res.writeHead(status,{'Content-Type':'application/json','Cache-Control':'no-store'});res.end(JSON.stringify(value));};
  if(req.headers.host!==new URL(origin).host){send(403,{error:'Open the setup URL printed in the server terminal.'});return;}
  res.setHeader('Content-Security-Policy',"default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'");res.setHeader('Referrer-Policy','no-referrer');res.setHeader('X-Content-Type-Options','nosniff');
  const assets={'/':'index.html','/setup.js':'setup.js','/setup.css':'setup.css'};
  if(req.method==='GET'&&req.url==='/sentinel.png'){res.setHeader('Content-Type','image/png');res.end(readFileSync(fileURLToPath(new URL('../frontend/public/brand/sentinel.png',import.meta.url))));return;}
  if(req.method==='GET'&&assets[req.url]){res.setHeader('Content-Type',req.url.endsWith('.js')?'text/javascript':req.url.endsWith('.css')?'text/css':'text/html');res.setHeader('Cache-Control','no-store');res.end(readFileSync(join(fileURLToPath(new URL('./server-setup/',import.meta.url)),assets[req.url])));return;}
  if(req.headers['x-sentinel-setup']!==token||(req.headers.origin&&req.headers.origin!==origin)){send(403,{error:'This setup session is private. Reopen its link from the server terminal.'});return;}
  if(req.method==='GET'&&req.url==='/status'){send(200,serverReadiness(root,env));return;}
  if(req.method!=='POST'||!['/email','/ai','/https','/finish'].includes(req.url)){send(404,{error:'Not found'});return;}
  if(req.headers.origin!==origin||!req.headers['content-type']?.startsWith('application/json')){send(403,{error:'Invalid setup request.'});return;}
  if(busy){send(409,{error:'Please wait for the current setup step to finish.'});return;}busy=true;
  try{
   let raw='';for await(const chunk of req){raw+=chunk;if(raw.length>16384)throw new Error('Setup form is too large.');}let input;try{input=JSON.parse(raw);}catch{throw new Error('Invalid setup form.');}
   if(req.url==='/email')await emailWriter(root,input);
   if(req.url==='/ai')saveAI(root,input);
   if(req.url==='/https')saveHTTPS(root,input);
   if(req.url==='/finish'){
    if(!serverReadiness(root,env).ready)throw new Error('Complete email, AI and HTTPS setup first.');
    send(200,{complete:true});complete();setTimeout(()=>server.close(),100);return;
   }
   send(200,serverReadiness(root,env));
  }catch(error){send(400,{error:error.message});}finally{busy=false;}
 });
 server.on('error',fail);await new Promise((resolve,reject)=>{server.once('error',reject);server.listen(0,'127.0.0.1',resolve);});origin='http://127.0.0.1:'+server.address().port;
 const cancel=()=>{server.closeAllConnections();server.close();fail(new Error('Server setup cancelled.'));};signal?.addEventListener('abort',cancel,{once:true});
 done.finally(()=>signal?.removeEventListener('abort',cancel)).catch(()=>{});
 return {url:origin+'/#'+token,done,close:cancel};
}
export async function ensureServerSetup(root,{signal,force=false}={}){
 if(!force&&serverReadiness(root).ready)return;
 const setup=await startSetupServer(root,{signal});console.log('Server setup is required. Complete the private setup page on this computer:\n'+setup.url+'\nKeep this terminal open. No shared server is listening yet.');
 const command=process.platform==='win32'?'rundll32.exe':'xdg-open';const args=process.platform==='win32'?['url.dll,FileProtocolHandler',setup.url]:[setup.url];
 const browser=spawn(command,args,{windowsHide:true,stdio:'ignore'});browser.on('error',()=>console.log('Open the setup link printed above in your browser on this computer.'));
 await setup.done;
 console.log('Server configuration saved. Starting LAN HTTPS and the shared server…');
}
