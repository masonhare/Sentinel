const button=document.querySelector('#retry'),guest=document.querySelector('#guest');
let timer,stopped=false,checking=false,online=false;
function connecting(){checking=true;clearTimeout(timer);document.querySelector('#title').textContent='Connecting to server';document.querySelector('#status').textContent='Connecting to Sentinel…';document.querySelector('#status').classList.remove('server-available');document.querySelector('#offline').hidden=true;document.querySelector('#spinner').hidden=false;}
function availability(available,message){
 online=available;const section=document.querySelector('#offline');
 document.querySelector('#title').textContent=available?'Sentinel is available':'Your network, on this computer';
 document.querySelector('#status').textContent=available?'Sentinel servers are now available. Sign in to access your account and shared workspaces.':message||'Sentinel servers are unavailable. You can use your own network in guest mode.';
 document.querySelector('#status').classList.toggle('server-available',available);section.classList.toggle('server-online',available);
 button.textContent=available?'Sign in':'Try again';
 if(available)section.prepend(button);else section.append(button);
}
async function poll(){
 if(stopped||checking)return;
 try{const state=await window.sentinelDesktop.serverStatus();if(!stopped&&!checking)availability(state.online,state.message);}catch{if(!stopped&&!checking)availability(false);}
 if(!stopped&&!checking)timer=setTimeout(()=>void poll(),10000);
}
guest.addEventListener('click',async()=>{if(guest.disabled)return;checking=true;clearTimeout(timer);document.querySelector('#guest-error').hidden=true;guest.disabled=true;guest.textContent='Opening your network…';try{await window.sentinelDesktop.guest();}catch(error){checking=false;guest.disabled=false;guest.textContent='Continue as guest';const feedback=document.querySelector('#guest-error');feedback.textContent=error.message||'Your local workspace could not open. Please try again.';feedback.hidden=false;void poll();}});
window.sentinelDesktop.connectionState().then(state=>{
 document.querySelector('#status').textContent=state.message;document.querySelector('#title').textContent=state.title||'Connecting to server';
 if(state.guestError){const feedback=document.querySelector('#guest-error');feedback.textContent=state.guestError;feedback.hidden=false;}
 const offline=state.phase==='offline';document.querySelector('#offline').hidden=!offline;document.querySelector('#spinner').hidden=offline;
 if(offline)document.querySelector('#title').textContent='Your network, on this computer';button.hidden=!state.canRetry;
 if(offline&&state.canRetry)void poll();
}).catch(()=>{document.querySelector('#status').textContent='Sentinel could not connect. Please restart the app.';});
button.addEventListener('click',async()=>{connecting();try{await window.sentinelDesktop.retry();}catch{checking=false;button.disabled=false;document.querySelector('#offline').hidden=false;document.querySelector('#spinner').hidden=true;availability(online);void poll();}});
document.querySelector('#window-minimize').addEventListener('click',()=>void window.sentinelDesktop.minimize());
document.querySelector('#window-maximize').addEventListener('click',()=>void window.sentinelDesktop.maximize());
document.querySelector('#window-close').addEventListener('click',()=>void window.sentinelDesktop.close());
for(const [id,path]of [['window-minimize','M3 6h6'],['window-maximize','M2.5 2.5h7v7h-7z'],['window-close','M3 3l6 6M9 3l-6 6']]){
 const icon=document.createElementNS('http://www.w3.org/2000/svg','svg');icon.setAttribute('viewBox','0 0 12 12');icon.setAttribute('width','12');icon.setAttribute('height','12');icon.setAttribute('aria-hidden','true');
 const shape=document.createElementNS('http://www.w3.org/2000/svg','path');shape.setAttribute('d',path);shape.setAttribute('fill','none');shape.setAttribute('stroke','currentColor');shape.setAttribute('stroke-width','1');icon.append(shape);document.querySelector('#'+id).replaceChildren(icon);
}
window.addEventListener('beforeunload',()=>{stopped=true;clearTimeout(timer);});
