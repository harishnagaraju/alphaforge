import { useState, type FormEvent } from "react";
import { ArrowLeft, Mail, LockKeyhole } from "lucide-react";
const API=import.meta.env.VITE_API_BASE_URL||"/api/v1";
export default function PasswordRecovery({initialMode="request",onBack}:{initialMode?:"request"|"reset";onBack?:()=>void}){
 const [mode]=useState(initialMode);const [email,setEmail]=useState("");const [password,setPassword]=useState("");const [confirm,setConfirm]=useState("");
 const [message,setMessage]=useState("");const [error,setError]=useState("");const [busy,setBusy]=useState(false);
 async function submit(e:FormEvent){e.preventDefault();setBusy(true);setError("");setMessage("");
  try{
   const path=mode==="request"?"/auth/password-reset/request":"/auth/password-reset/confirm";
   const payload=mode==="request"?{email}:{token:new URLSearchParams(window.location.search).get("token")||"",password};
   if(mode==="reset"&&password!==confirm)throw new Error("The passwords do not match.");
   const response=await fetch(API+path,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(payload)});
   const data=await response.json();if(!response.ok)throw new Error(data.error||"Password recovery failed.");setMessage(data.message||"Password updated.");
  }catch(err){setError(err instanceof Error?err.message:"Unable to complete request");}finally{setBusy(false)}
 }
 return <section className="portfolio"><div className="sectionhead"><div><div className="eyebrow">ALPHAFORGE / ACCOUNT RECOVERY</div><h2>{mode==="request"?"Forgot your password?":"Choose a new password"}</h2><p>{mode==="request"?"Enter your account email and we will send a secure reset link.":"Reset links expire after 30 minutes and can only be used once."}</p></div><LockKeyhole className="secure"/></div>
 <form className="authform recoveryform" onSubmit={submit}>{mode==="request"?<label>ACCOUNT EMAIL<input type="email" autoComplete="email" value={email} onChange={e=>setEmail(e.target.value)} required/></label>:<><label>NEW PASSWORD<input type="password" autoComplete="new-password" minLength={12} maxLength={128} value={password} onChange={e=>setPassword(e.target.value)} required/></label><label>CONFIRM PASSWORD<input type="password" autoComplete="new-password" minLength={12} maxLength={128} value={confirm} onChange={e=>setConfirm(e.target.value)} required/></label></>}<button className="primary" disabled={busy}>{busy?"PLEASE WAIT…":mode==="request"?"SEND RESET LINK":"UPDATE PASSWORD"} <Mail size={15}/></button></form>
 {message&&<div className="success">{message}</div>}{error&&<div className="error">{error}</div>}
 {onBack&&<button className="textbutton" onClick={onBack}><ArrowLeft size={14}/> Back to sign in</button>}
 </section>
}