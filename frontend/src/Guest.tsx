import { useCallback, useEffect, useRef, useState } from "react";
import App from "./App";
import LoadingScreen from "./LoadingScreen";
import { Icon } from "./ui";
import "./Portal.css";

function SignInUnavailable({online,message,onRetry,onDismiss,returnFocus}:{online:boolean;message?:string;onRetry:()=>void;onDismiss:()=>void;returnFocus:()=>void}){
 const dialog=useRef<HTMLDialogElement>(null);
 useEffect(()=>{const current=dialog.current;if(current?.showModal)current.showModal();else current?.setAttribute('open','');return()=>{if(current?.open&&current.close)current.close();returnFocus();};},[returnFocus]);
 return <dialog ref={dialog} className="guest-signin-dialog" aria-labelledby="guest-signin-title" aria-describedby="guest-signin-description" onCancel={event=>{event.preventDefault();onDismiss();}}>
  <span className="guest-signin-dialog-icon" data-online={online}><Icon name="devices" size={24}/></span>
  <h2 id="guest-signin-title">{online?'Sentinel is available':'Sign-in is currently unavailable'}</h2>
  <p id="guest-signin-description">{online?'The server is back online. You can sign in now or continue using your local workspace.':message||'We couldn’t reach the Sentinel server.'}</p>
  {!online&&<small>You can keep monitoring your network; your saved history is still available. We’ll keep checking for the server in the background.</small>}
  <div className="guest-signin-dialog-actions"><button className="guest-signin-retry" onClick={onRetry}>{online?'Sign in':'Try again'}</button><button onClick={onDismiss}>Continue in guest mode</button></div>
 </dialog>;
}

export default function Guest(){
 const [busy,setBusy]=useState(false);const [captureWarning,setCaptureWarning]=useState("");
 const [online,setOnline]=useState<boolean>();
 const [signInFailed,setSignInFailed]=useState(false);
 const [signInMessage,setSignInMessage]=useState<string>();
 const signInButton=useRef<HTMLButtonElement>(null);
 const returnFocus=useCallback(()=>signInButton.current?.focus(),[]);
 useEffect(()=>{
  const probe=window.sentinelDesktop?.serverStatus;if(!probe)return;
  let stopped=false;let timer:ReturnType<typeof setTimeout>;
  async function check(){
   let available:boolean;try{available=(await probe!()).online;}catch{available=false;}
   if(stopped)return;
   setOnline(available);timer=setTimeout(()=>void check(),10000);
  }
  void check();return()=>{stopped=true;clearTimeout(timer);};
 },[]);
 useEffect(()=>{void window.sentinelDesktop?.status().then(status=>setCaptureWarning(status.error||"")).catch(()=>{});},[]);
 async function signIn(){
  setSignInFailed(false);setSignInMessage(undefined);setBusy(true);
  try{const result=await window.sentinelDesktop?.signIn();if(!result?.online){setSignInMessage(result?.message);setOnline(false);setSignInFailed(true);}}
  catch{setOnline(false);setSignInFailed(true);}
  finally{setBusy(false);}
 }
 return <>
  {busy&&<div className="guest-signin-loading"><LoadingScreen initial/></div>}
  {signInFailed&&!busy&&<SignInUnavailable online={online===true} message={signInMessage} onRetry={()=>void signIn()} onDismiss={()=>setSignInFailed(false)} returnFocus={returnFocus}/>}
  <header className="guest-header" aria-label="Guest workspace">
   <div className="guest-workspace"><span className="guest-workspace-icon"><Icon name="devices" size={20}/></span><div><div className="guest-workspace-title"><strong>My network</strong><span className="guest-mode-badge">Guest mode</span></div><small>This computer</small></div></div>
   <div className="guest-account-action"><span>Sharing, reports &amp; AI</span><button ref={signInButton} disabled={busy} onClick={()=>void signIn()}>{busy?"Connecting…":"Sign in"}<span aria-hidden="true">→</span></button></div>
  </header>
  <div className="guest-connection" data-state={online===true?'online':online===false?'offline':'checking'} role={online===false?'alert':online===true?'status':undefined}>
   <div className="guest-connection-copy"><span className="guest-connection-dot" aria-hidden="true"/><strong>{online===true?'Server available':online===false?'Server offline':'Checking server'}</strong><span className="guest-connection-description">{online===true?'Sign in to connect.':online===false?'Your local workspace is available.':'Local access stays available.'}</span></div>
   <span className="guest-connection-note">{online===true?'Ready to sign in':'Reconnecting automatically'}</span>
  </div>
  {captureWarning&&<div className="portal-feedback guest-notice" role="status">{captureWarning}</div>}
  <App guest/>
 </>;
}
