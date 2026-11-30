const {createHash}=require('node:crypto');

function serverOrigin(value){
 const url=new URL(value);
 if(url.protocol!=='https:'||!url.hostname||url.username||url.password||url.search||url.hash||(url.pathname!=='/'&&url.pathname!==''))throw new Error('Enter an HTTPS server address without a path, password or query.');
 return url.origin;
}
function collectionKey(server,user,workspace,mode){
 if(!user||!workspace||!['live','demo'].includes(mode))throw new Error('Invalid local collection identity.');
 return createHash('sha256').update(JSON.stringify([serverOrigin(server),user,workspace,mode])).digest('hex');
}
function portalLink(value,server){
 const url=new URL(value);
 if(url.origin!==serverOrigin(server)||url.username||url.password||url.pathname!=='/')throw new Error('This link belongs to another Sentinel server.');
 if(!url.searchParams.has('invite')&&!new URLSearchParams(url.hash.slice(1)).has('reset')&&url.searchParams.get('launch')!=='desktop')throw new Error('Use a Sentinel desktop, invitation or password reset link.');
 return url.href;
}
function launchMode(args){return args.includes('--demo')?'demo':'live';}
function startupConfig(managed,saved,mode){
 const config={server:serverOrigin(managed.server),mode};
 if(saved?.server===config.server&&saved.mode===mode){config.active=saved.active;config.paused=saved.paused;}
 return config;
}
function serverCollectionMode(metadata){
 const serverMode=metadata.collectionMode||(metadata.demoAccounts?'demo':'live');
 if(!['live','demo'].includes(serverMode))throw new Error('The Sentinel server returned an unsupported collection mode.');
 return serverMode;
}
function connectedConfig(current,saved,metadata){
 const mode=serverCollectionMode(metadata);
 return startupConfig(current,current.mode===mode?current:saved,mode);
}
function invitationClipboardText(value,server){
 if(typeof value!=='string'||value.length>8192)throw new Error('Invalid invitation link.');
 const link=portalLink(value,server),url=new URL(link);
 if(!url.searchParams.get('invite')||url.hash)throw new Error('Invalid invitation link.');
 return link;
}
module.exports={serverOrigin,collectionKey,portalLink,launchMode,startupConfig,serverCollectionMode,connectedConfig,invitationClipboardText};
