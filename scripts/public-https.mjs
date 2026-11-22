import {readFileSync,existsSync} from 'node:fs';
import {resolve,join,dirname} from 'node:path';
import {lookup} from 'node:dns/promises';
import {setTimeout as delay} from 'node:timers/promises';

export function publicHTTPS(root) {
  const path=join(root,'.sentinel','shared','config','public-https.json');
  if(!existsSync(path))return undefined;
  let config;
  try{config=JSON.parse(readFileSync(path,'utf8').replace(/^\uFEFF/,''));}catch{throw new Error('Invalid .sentinel/shared/config/public-https.json');}
  if(!/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.duckdns\.org$/.test(config.hostname||''))throw new Error('Set your registered DuckDNS hostname in .sentinel/shared/config/public-https.json');
  if(typeof config.tokenFile!=='string'||!config.tokenFile)throw new Error('Configure a private DuckDNS tokenFile path');
  return {...config,path,pem:join(root,'.sentinel','shared','https','certificates','portal.pem'),directory:join(root,'.sentinel','shared','https','certificates'),tokenFile:resolve(dirname(path),config.tokenFile)};
}

export async function verifyPrivateDNS(hostname,address,resolveHost=lookup,{attempts=10,delayMs=2000,signal}={}) {
  for(let attempt=0;attempt<attempts;attempt++){
    signal?.throwIfAborted();
    try{const values=await resolveHost(hostname,{all:true});if(values.length&&values.every(v=>v.address===address))return;}catch{}
    if(attempt<attempts-1)await delay(delayMs,undefined,{signal});
  }
  throw new Error('The hostname does not resolve to this LAN address yet. Check DNS propagation or your router’s DNS-rebinding protection. No public listener was started.');
}
