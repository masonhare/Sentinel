import { useState } from "react";
import SentinelLogo from "./SentinelLogo";

export default function PasswordRecovery({ token = "", initialEmail = "", onBack }: { token?: string; initialEmail?: string; onBack: (message?: string) => void }) {
 const [email,setEmail]=useState(initialEmail);
 const [password,setPassword]=useState("");const [repeat,setRepeat]=useState("");
 const [busy,setBusy]=useState(false);const [error,setError]=useState("");const [notice,setNotice]=useState("");
 async function submit(){
  setError("");
  if(token && password!==repeat){setError("New passwords do not match.");return;}
  setBusy(true);
  try{
   const response=await fetch(`/api/portal/${token?"reset-password":"forgot-password"}`,{method:"POST",credentials:"same-origin",headers:{"Content-Type":"application/json"},body:JSON.stringify(token?{token,newPassword:password}:{email})});
   const result=await response.json();if(!response.ok)throw new Error(result.error||"Could not complete your request. Try again.");
   if(token){setPassword("");setRepeat("");onBack(result.message);}else{setNotice(result.message);}
  }catch(e){setError(e instanceof Error?e.message:"Could not complete your request. Try again.");}finally{setBusy(false);}
 }
 return <main className="portal-login"><form className="portal-card" onSubmit={e=>{e.preventDefault();void submit();}} aria-label={token?"Reset password":"Request password reset"}>
  <span className="portal-brand"><SentinelLogo className="portal-auth-logo"/>SENTINEL</span><h1>{token?"Choose a new password":"Forgot password?"}</h1>
  {token && !window.sentinelDesktop && <a href={`sentinel://open?url=${encodeURIComponent(location.origin+"/#reset="+token)}`}>Open in Sentinel desktop app</a>}
  <p>{token?"Use at least 12 characters. Updating your password signs out all sessions.":"Enter your sign-in email and we’ll email you a link to reset your password."}</p>
  {token?<><label>New password<input autoFocus required type="password" autoComplete="new-password" minLength={12} maxLength={1024} value={password} disabled={busy} onChange={e=>setPassword(e.target.value)}/></label><label>Confirm new password<input required type="password" autoComplete="new-password" minLength={12} maxLength={1024} value={repeat} disabled={busy} onChange={e=>setRepeat(e.target.value)}/></label></>:<label>Account email<input autoFocus required type="email" autoComplete="username" value={email} disabled={busy} onChange={e=>{setEmail(e.target.value);setNotice("");}}/></label>}
  {notice && <p role="status">{notice}</p>}{error && <p role="alert">{error}</p>}
  {!notice && <button disabled={busy}>{busy?"Please wait…":token?"Save new password":"Email reset link"}</button>}
  <button type="button" disabled={busy} onClick={()=>onBack()}>Back to sign in</button>
  {!token && <small>Use a real inbox belonging to your account. Reset links expire in 30 minutes; open them on the Sentinel host’s LAN.</small>}
 </form></main>;
}
