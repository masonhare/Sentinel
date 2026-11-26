import {existsSync,readFileSync,mkdirSync,writeFileSync} from 'node:fs';
import {join,resolve} from 'node:path';
import {resolveLAN} from './desktop-lan.mjs';

export function writeClientDeployment(root,server,mode='live'){
 const url=new URL(server);if(url.protocol!=='https:'||url.username||url.password)throw new Error('Desktop deployment requires HTTPS.');
 const folder=join(root,'.sentinel/shared/config');mkdirSync(folder,{recursive:true});
 const profile={server:url.origin,mode};
 writeFileSync(join(folder,'desktop-client.json'),JSON.stringify(profile,null,2),{mode:0o600});return profile;
}
export function clientDeployment(root,override=process.env.SENTINEL_CLIENT_CONFIG){
 const file=override?resolve(override):join(root,'.sentinel/shared/config/desktop-client.json');
 if(existsSync(file))return JSON.parse(readFileSync(file,'utf8').replace(/^\uFEFF/,''));
 const desktopFile=join(root,'.sentinel/shared/config/desktop-launch.json');
 const settings=existsSync(desktopFile)?JSON.parse(readFileSync(desktopFile,'utf8')):{};
 const hostnameFile=join(root,'.sentinel/shared/config/public-https.json');
 if(existsSync(hostnameFile)){
  const {hostname}=JSON.parse(readFileSync(hostnameFile,'utf8'));
  return {server:`https://${hostname}:${settings.lanPort||8443}`,mode:'live'};
 }
 const lan=resolveLAN(settings);
 if(!lan.lanAddress)throw new Error('Administrator: start the shared LAN server before building its desktop installer.');
 return {server:`https://${lan.lanAddress}`,mode:'live'};
}
// One distributable installer: running a demo server never changes app defaults.
export function installerDeployment(root){return {...clientDeployment(root),mode:'live'};}
