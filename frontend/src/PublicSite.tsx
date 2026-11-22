import { useEffect, useState } from "react";
import SentinelLogo from "./SentinelLogo";
import PasswordRecovery from "./PasswordRecovery";
import "./PublicSite.css";
import releaseNotes from "../../cmd/sentinel-portal/release.json";

type Account={user:{id:string;name:string;email:string};csrf:string};
type Invitation={workspaceName:string;email:string;expires:string};
type Release={available:boolean;size:number};
async function api<T>(path:string,data?:unknown,csrf?:string,signal?:AbortSignal):Promise<T>{
 const response=await fetch('/api/portal/'+path,{credentials:'same-origin',signal,method:data===undefined?'GET':'POST',headers:{...(data===undefined?{}:{'Content-Type':'application/json'}),...(csrf?{'X-Sentinel-CSRF':csrf}:{})},...(data===undefined?{}:{body:JSON.stringify(data)})});
 const value=await response.json();if(!response.ok)throw new Error(value.error||'Sentinel could not complete this request.');return value;
}
export default function PublicSite(){
 const [invite]=useState(()=>new URLSearchParams(location.search).get('invite')||'');
 const [reset,setReset]=useState(()=>new URLSearchParams(location.hash.slice(1)).get('reset')||'');
 const [auth,setAuth]=useState(()=>!!invite||new URLSearchParams(location.search).get('auth')==='signin');
 const [register,setRegister]=useState(false),[forgot,setForgot]=useState(false);
 const [account,setAccount]=useState<Account>(),[details,setDetails]=useState<Invitation>(),[release,setRelease]=useState<Release>();
 const [checking,setChecking]=useState(()=>!!invite||auth),[busy,setBusy]=useState(false),[accepted,setAccepted]=useState(false);
 const [error,setError]=useState(''),[notice,setNotice]=useState('');
 const desktopLink='sentinel://open?url='+encodeURIComponent(location.origin+'/?launch=desktop');
 useEffect(()=>{
  const controller=new AbortController(),url=new URL(location.href);url.searchParams.delete('invite');if(reset)url.hash='';history.replaceState(null,'',url);
  fetch('/downloads/release.json',{signal:controller.signal}).then(r=>r.ok?r.json():{available:false,size:0}).then(value=>{if(!controller.signal.aborted)setRelease(value);}).catch(()=>{});
  if(auth)void api<Account>('me',undefined,undefined,controller.signal).then(value=>{if(!controller.signal.aborted)setAccount(value);}).catch(()=>{}).finally(()=>{if(!controller.signal.aborted)setChecking(false);});
  return()=>controller.abort();
 },[auth,reset]);
 useEffect(()=>{
  if(!account||!invite||accepted)return;
  const controller=new AbortController();void api<Invitation>('invitation-details',{token:invite},account.csrf,controller.signal).then(value=>{if(!controller.signal.aborted)setDetails(value);}).catch(e=>{if(!controller.signal.aborted)setError(e.message);});return()=>controller.abort();
 },[account,invite,accepted]);
 async function login(event:React.FormEvent<HTMLFormElement>){
  event.preventDefault();const fields=new FormData(event.currentTarget);setBusy(true);setError('');setNotice('');
  try{const value=await api<Account>(register?'register':'login',{email:fields.get('email'),password:fields.get('password'),...(register?{name:fields.get('name')}:{})});setAccount(value);}
  catch(failure){setError((failure as Error).message);}finally{setBusy(false);}
 }
 async function accept(){if(!account||!details||busy)return;setBusy(true);setError('');try{await api('accept',{token:invite},account.csrf);setAccepted(true);}catch(failure){setError((failure as Error).message);}finally{setBusy(false);}}
 async function logout(){if(!account)return;setBusy(true);setError('');try{await api('logout',{},account.csrf);setAccount(undefined);setDetails(undefined);setAccepted(false);}catch(failure){setError((failure as Error).message);}finally{setBusy(false);}}
 if(reset||forgot)return <PasswordRecovery token={reset} onBack={message=>{setReset('');setForgot(false);setAuth(true);setAccount(undefined);setNotice(message||'');}}/>;
 if(auth){
  const wrongAccount=!!details?.email&&details.email.toLowerCase()!==account?.user.email.toLowerCase();
  return <main className="public-auth"><section className="public-auth-card"><a className="public-brand" href="/"><SentinelLogo/><span>SENTINEL<small>DESKTOP NETWORK MONITORING</small></span></a>
   {checking?<><h1>Checking your session</h1><p role="status">Connecting to Sentinel…</p></>:!account?<>
    <span className="public-eyebrow">{invite?'WORKSPACE INVITATION':'SENTINEL ACCOUNT'}</span><h1>{register?'Create your account':'Sign in to continue'}</h1><p>{invite?'Sign in before reviewing and accepting your invitation.':'Use your Sentinel account. Network monitoring runs in the desktop app.'}</p>
    <form onSubmit={event=>void login(event)}>{register&&<label>Your name<input name="name" required maxLength={120} autoComplete="name"/></label>}<label>Email<input name="email" type="email" required autoComplete="username"/></label><label>Password<input name="password" type="password" required minLength={register?12:undefined} maxLength={1024} autoComplete={register?'new-password':'current-password'}/></label>{register&&<small>Use at least 12 characters.</small>}{error&&<p role="alert">{error}</p>}{notice&&<p role="status">{notice}</p>}<button className="public-primary" disabled={busy}>{busy?'Please wait…':register?'Create account':'Sign in'}</button></form>
    <div className="public-auth-links"><button onClick={()=>{setRegister(!register);setError('');}}>{register?'Already have an account? Sign in':'Create an account'}</button>{!register&&<button onClick={()=>setForgot(true)}>Forgot password?</button>}</div>
   </>:invite?<>
    <span className="public-eyebrow">WORKSPACE INVITATION</span><h1>{accepted?'You’re connected':'Accept your invitation'}</h1>
    <p>Signed in as <strong>{account.user.email}</strong></p>
    {accepted?<><div className="public-accepted"><span aria-hidden="true">✓</span><div><strong>Invitation accepted</strong><p>{details?.workspaceName} is now available in your desktop app.</p></div></div><a className="public-primary" href={desktopLink}>Open Sentinel</a><a className="public-text-link" href="/">Need the app? Download for Windows</a></>:<>
     {details?<><div className="public-invite-details"><h2>{details.workspaceName}</h2><span>Investigator access</span><p>View shared network evidence, add notes and record investigation outcomes.</p><small>Expires {new Date(details.expires).toLocaleString()}</small></div>{wrongAccount&&<p role="alert">This invitation is for {details.email}. Sign out and use that account.</p>}<button className="public-primary" disabled={busy||wrongAccount} onClick={()=>void accept()}>{busy?'Accepting…':'Accept invitation'}</button></>:!error&&<p role="status">Checking invitation…</p>}
     {error&&<p role="alert">{error}</p>}<button className="public-text-button" disabled={busy} onClick={()=>void logout()}>Sign out / use another account</button>
    </>}
   </>:<><h1>You’re signed in</h1><p>Open the desktop app to monitor your network and view shared workspaces.</p><a className="public-primary" href={desktopLink}>Open Sentinel</a><a className="public-text-link" href="/">Download for Windows</a><button className="public-text-button" disabled={busy} onClick={()=>void logout()}>Sign out</button></>}
   <footer>Accounts and invitations online. Your network workspace in the desktop app.</footer>
  </section></main>;
 }
 return <main className="public-download"><div className="public-site-shell"><header className="public-site-header"><a className="public-brand" href="/"><SentinelLogo/><span>SENTINEL<small>NETWORK MONITORING</small></span></a><a href={desktopLink}>Already installed? Open Sentinel <span aria-hidden="true">↗</span></a></header>
  <section className="public-hero"><div className="public-hero-copy"><span className="public-eyebrow"><span aria-hidden="true">●</span> BUILT FOR YOUR NETWORK</span><h1>Your network.<br/><span>In focus.</span></h1><p>See your devices. Understand what changed. Give IT the evidence to investigate—with Sentinel for Windows.</p><div className="public-release-label"><span className="public-version">v{releaseNotes.version}</span><span>Windows desktop preview</span></div><div className="public-download-actions">{release?.available?<a className="public-primary public-download-button" href="/downloads/windows"><svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true" fill="currentColor"><path d="M2 3h9v9H2zm11 0h9v9h-9zM2 14h9v9H2zm11 0h9v9h-9z"/></svg>Download for Windows <span aria-hidden="true">↓</span></a>:<button className="public-primary" disabled>{release?'Installer not available yet':'Checking download…'}</button>}<small>Windows 10/11 · 64-bit{release?.available&&release.size>0?` · ${Math.round(release.size/1048576)} MB`:''}</small>{release&&!release.available&&<p className="public-download-note">The download will be available once this server has a Windows installer.</p>}</div><div className="public-local-note"><span aria-hidden="true">◈</span> Start locally without an account. Sign in for shared workspaces, reports and AI.</div></div>
   <div className="public-hero-art"><div className="public-art-glow"/><img src="/brand/sentinel.png" alt="Sentinel logo"/><div className="public-art-caption"><span aria-hidden="true">●</span> YOUR NETWORK. YOUR WORKSPACE.</div></div>
  </section>
  <section className="public-release-section" aria-labelledby="release-notes-heading">
   <div className="public-section-heading"><div><span className="public-eyebrow">WHAT’S NEW</span><h2 id="release-notes-heading">Changelog</h2></div><a href={`https://github.com/Andromeda-Skyline/Project-Sentinel/tree/${releaseNotes.tag}`} target="_blank" rel="noreferrer">View source for v{releaseNotes.version} <span aria-hidden="true">↗</span></a></div>
   <details className="public-changelog" open><summary><span>Sentinel <span className="public-version">v{releaseNotes.version}</span></span><time dateTime={releaseNotes.date}>{new Intl.DateTimeFormat('en-US',{year:'numeric',month:'long',day:'numeric',timeZone:'UTC'}).format(new Date(releaseNotes.date+'T00:00:00Z'))}</time><span className="public-changelog-chevron" aria-hidden="true"/></summary><div className="public-changelog-body"><p className="public-release-title">{releaseNotes.title}</p>{releaseNotes.groups.map(group=><section key={group.title}><h3>{group.title}</h3><ul>{group.items.map(item=><li key={item}>{item}</li>)}</ul></section>)}</div></details>
  </section>
  <section className="public-features" aria-label="Sentinel features"><article><span>01 / VISIBILITY</span><h2>Know what’s connected</h2><p>Discover devices and explore the network traffic visible to your computer.</p></article><article><span>02 / INVESTIGATION</span><h2>Understand the change</h2><p>Review recorded findings, learn traffic baselines and keep investigation notes together.</p></article><article><span>03 / COLLABORATION</span><h2>Bring IT into the picture</h2><p>Share workspace access and send reports through your Sentinel server.</p></article></section>
  <footer className="public-site-footer"><span>Sentinel · Network monitoring for Windows</span><span>The browser handles downloads, invitations and account recovery.</span></footer>
 </div></main>;
}
