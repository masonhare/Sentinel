import { useState } from "react";
import { applyAuth } from "./api";
import { portalSession } from "./portalSession";

export default function AccountSettings() {
 const [mode,setMode]=useState<"password"|"delete">();
 const [current,setCurrent]=useState("");const [next,setNext]=useState("");const [repeat,setRepeat]=useState("");const [confirmation,setConfirmation]=useState("");
 const [busy,setBusy]=useState(false);const [error,setError]=useState("");
 const [resetNotice,setResetNotice]=useState("");
 function close(){setMode(undefined);setCurrent("");setNext("");setRepeat("");setConfirmation("");setError("");setResetNotice("");}
 async function requestReset(){
  const email=portalSession()?.user.email;
  if(!email){setError("Your session ended. Sign in again to continue.");return;}
  setBusy(true);setError("");setResetNotice("");
  try{
   const response=await fetch("/api/portal/forgot-password",applyAuth({method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({email})}));
   const result=await response.json();if(!response.ok)throw new Error(result.error||"Could not request a reset link. Try again.");
   setResetNotice(`Reset link requested for ${email}. Check your inbox and spam folder. The link expires in 30 minutes.`);
  }catch(e){setError(e instanceof Error?e.message:"Could not request a reset link. Try again.");}finally{setBusy(false);}
 }
 async function submit(){
  setError("");
  if(mode==="password" && next!==repeat){setError("New passwords do not match.");return;}
  if(mode==="password" && next===current){setError("Choose a different password.");return;}
  setBusy(true);
  try{
   const response=await fetch(`/api/portal/account/${mode}`,applyAuth({method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({currentPassword:current,...(mode==="password"?{newPassword:next}:{confirmation})})}));
   const result=await response.json();if(!response.ok)throw new Error(result.error||"Account could not be updated.");
   if(mode==="delete" && window.sentinelDesktop)await window.sentinelDesktop.stop();
   window.dispatchEvent(new CustomEvent("sentinel-account-ended",{detail:mode==="password"?"Password changed. Sign in with your new password.":"Your account has been deleted."}));close();
  }catch(e){setError(e instanceof Error?e.message:"Account could not be updated.");}finally{setBusy(false);}
 }
 const accountForm = mode && <form className="account-settings-form" aria-label={mode==="password"?"Change your password":"Confirm account deletion"} onSubmit={e=>{e.preventDefault();void submit();}}>
   <h3>{mode==="password"?"Change your password":"Delete your account?"}</h3>
   {mode==="delete" && <><p>Your sign-in and sessions will be deleted. Your owned workspaces will close for everyone, and their invitations, email settings and collector access will be revoked.</p><p>Comments in other people’s workspaces remain as “Deleted account.” Saved network databases, captures and exports stay on the host computer. Stop Sentinel to stop any local collection.</p><p><strong>This cannot be undone.</strong></p></>}
   <fieldset disabled={busy}><label>Current password<input autoFocus required type="password" autoComplete="current-password" maxLength={1024} value={current} onChange={e=>setCurrent(e.target.value)}/></label>
   {mode==="password" && <div className="account-recovery"><small>Forgot your current password?</small><button type="button" disabled={busy||!!resetNotice} onClick={()=>void requestReset()}>Email me a reset link</button>{resetNotice && <p role="status">{resetNotice}</p>}</div>}
   {mode==="password"?<><label>New password<input required type="password" autoComplete="new-password" minLength={12} maxLength={1024} value={next} onChange={e=>setNext(e.target.value)}/></label><small>Use at least 12 characters.</small><label>Confirm new password<input required type="password" autoComplete="new-password" minLength={12} maxLength={1024} value={repeat} onChange={e=>setRepeat(e.target.value)}/></label></>:<label>Type DELETE MY ACCOUNT<input required autoComplete="off" value={confirmation} onChange={e=>setConfirmation(e.target.value)}/></label>}
   </fieldset>
   {error && <p role="alert">{error}</p>}
   <div className="row"><button className={mode==="delete"?"account-danger":""} type="submit" disabled={busy||!current||(mode==="delete"?confirmation!=="DELETE MY ACCOUNT":next.length<12||!repeat)}>{busy?"Saving…":mode==="delete"?"Permanently delete account":"Save new password"}</button><button type="button" disabled={busy} onClick={close}>Cancel</button></div>
  </form>;
 return <section className="settings-network account-settings" aria-labelledby="account-settings-heading">
  <div className="settings-row"><div><h2 id="account-settings-heading">Your account</h2><p>{portalSession()?.user.email || "Manage your sign-in and account."}</p></div></div>
  <div className="settings-row"><div><h3>Password</h3><p>Update your password and sign out all sessions.</p></div><button aria-expanded={mode==="password"} disabled={busy} onClick={()=>{close();setMode("password");}}>Change password</button></div>
  {mode==="password" && accountForm}
  <div className="settings-row"><div><h3>Delete account</h3><p>Permanently remove your account and close your owned workspaces.</p></div><button className="account-danger" aria-expanded={mode==="delete"} disabled={busy} onClick={()=>{close();setMode("delete");}}>Delete account…</button></div>
  {mode==="delete" && accountForm}
 </section>;
}
