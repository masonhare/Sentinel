const {contextBridge,ipcRenderer}=require('electron');
contextBridge.exposeInMainWorld('sentinelDesktop',Object.freeze({
 connectionState:()=>ipcRenderer.invoke('sentinel:connection-state'),
 retry:()=>ipcRenderer.invoke('sentinel:retry'),
 guest:async()=>{const result=await ipcRenderer.invoke('sentinel:guest');if(!result.ok)throw new Error(result.error||'Your local workspace could not open. Please try again.');return result;},
 signIn:()=>ipcRenderer.invoke('sentinel:sign-in'),
 serverStatus:()=>ipcRenderer.invoke('sentinel:server-status'),
 copyInvitation:value=>ipcRenderer.invoke('sentinel:copy-invitation',value),
 minimize:()=>ipcRenderer.invoke('sentinel:window','minimize'),
 maximize:()=>ipcRenderer.invoke('sentinel:window','maximize'),
 close:()=>ipcRenderer.invoke('sentinel:window','close'),
 connect:()=>ipcRenderer.invoke('sentinel:connect'),
 sessionChanged:()=>ipcRenderer.invoke('sentinel:session-changed'),
 status:()=>ipcRenderer.invoke('sentinel:status'),
 stop:()=>ipcRenderer.invoke('sentinel:stop')
}));

window.addEventListener('DOMContentLoaded',()=>{
 if(location.protocol==='sentinel-setup:')return;
 const chrome=document.createElement('div');chrome.id='sentinel-window-chrome';
 const title=document.createElement('span');title.className='window-title';title.textContent='Sentinel';chrome.append(title);
 for(const [action,label,path]of [['minimize','Minimize','M3 6h6'],['maximize','Maximize or restore','M2.5 2.5h7v7h-7z'],['close','Close','M3 3l6 6M9 3l-6 6']]){
  const button=document.createElement('button');button.type='button';button.setAttribute('aria-label',label);
  const icon=document.createElementNS('http://www.w3.org/2000/svg','svg');icon.setAttribute('viewBox','0 0 12 12');icon.setAttribute('width','12');icon.setAttribute('height','12');icon.setAttribute('aria-hidden','true');const shape=document.createElementNS('http://www.w3.org/2000/svg','path');shape.setAttribute('d',path);shape.setAttribute('stroke','currentColor');shape.setAttribute('stroke-width','1');shape.setAttribute('fill','none');icon.append(shape);button.append(icon);
  button.addEventListener('click',()=>void ipcRenderer.invoke('sentinel:window',action));chrome.append(button);
 }
 document.body.append(chrome);
});
