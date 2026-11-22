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
module.exports={serverOrigin,collectionKey,portalLink};
