const {lookup}=require('node:dns').promises;
const {networkInterfaces}=require('node:os');
const {isIP}=require('node:net');
// Never read a filesystem path suggested by a server on another computer.
async function isLocalServer(server,resolve=lookup,interfaces=networkInterfaces()){
 const host=new URL(server).hostname.replace(/^\[|\]$/g,'');
 const addresses=isIP(host)?[{address:host}]:await resolve(host,{all:true});
 const local=new Set(Object.values(interfaces).flat().filter(Boolean).map(item=>item.address));
 return addresses.length>0&&addresses.every(({address})=>address==='::1'||address.startsWith('127.')||local.has(address));
}
module.exports={isLocalServer};
