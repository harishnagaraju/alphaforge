import { useState, type FormEvent } from "react";
import { ArrowLeft, MessageCircle, LockKeyhole } from "lucide-react";
const API=import.meta.env.VITE_API_BASE_URL||"/api/v1";
export default function PasswordRecovery({onBack}:{onBack?:()=>void}){
 const [phone,setPhone]=useState("+91");const [otp,setOtp]=useState("");const [password,setPassword]=useState("");const [confirm,setConfirm]=useState("");
 const [sent,setSent]=useState(false);const [message,setMessage]=useState("");const [error,setError]=useState("");const [busy,setBusy]=useState(false);
 async function requestOTP(e:FormEvent){e.preventDefault();setBusy(true);setError("");setMessage("");
  try{const response=await fetch(API+"/auth/password-reset/otp/request",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({phone:phone.trim()})});const data=await response.json();if(!response.ok)throw new Error(data.error||"Could not request OTP.");setSent(true);setMessage(data.message||"If this number is registered, an OTP will arrive on WhatsApp.");}
  catch(err){setError(err instanceof Error?err.message:"Unable to request OTP");}finally{setBusy(false)}
 }
 async function verifyOTP(e:FormEvent){e.preventDefault();setBusy(true);setError("");setMessage("");
  try{if(password!==confirm)throw new Error("The passwords do not match.");const response=await fetch(API+"/auth/password-reset/otp/verify",{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({phone:phone.trim(),otp:otp.trim(),password})});const data=await response.json();if(!response.ok)throw new Error(data.error||"OTP verification failed.");setMessage(data.message||"Password updated. Please sign in.");setSent(false);setOtp("");setPassword("");setConfirm("");}
  catch(err){setError(err instanceof Error?err.message:"Unable to verify OTP");}finally{setBusy(false)}
 }
 return <section className="portfolio"><div className="sectionhead"><div><div className="eyebrow">ALPHAFORGE / ACCOUNT RECOVERY</div><h2>{sent?"Verify WhatsApp OTP":"Forgot your password?"}</h2><p>{sent?"Enter the 6-digit code sent to your WhatsApp number, then choose a new password.":"Enter the mobile number linked to your AlphaForge account. We will send a one-time code on WhatsApp."}</p></div><LockKeyhole className="secure"/></div>
 {!sent?<form className="authform recoveryform" onSubmit={requestOTP}><label>WHATSAPP MOBILE NUMBER<input type="tel" autoComplete="tel" placeholder="+919876543210" value={phone} onChange={e=>setPhone(e.target.value)} required/></label><p className="hint">Include country code, e.g. +91 for India.</p><button className="primary" disabled={busy}>{busy?"SENDING…":"SEND WHATSAPP OTP"} <MessageCircle size={15}/></button></form>
 :<form className="authform recoveryform" onSubmit={verifyOTP}><label>6-DIGIT OTP<input inputMode="numeric" autoComplete="one-time-code" pattern="[0-9]{6}" maxLength={6} value={otp} onChange={e=>setOtp(e.target.value.replace(/\D/g,"").slice(0,6))} required/></label><label>NEW PASSWORD<input type="password" autoComplete="new-password" minLength={12} maxLength={128} value={password} onChange={e=>setPassword(e.target.value)} required/></label><label>CONFIRM PASSWORD<input type="password" autoComplete="new-password" minLength={12} maxLength={128} value={confirm} onChange={e=>setConfirm(e.target.value)} required/></label><p className="hint">OTP expires in 5 minutes. Maximum 3 verification attempts.</p><button className="primary" disabled={busy}>{busy?"VERIFYING…":"VERIFY OTP & UPDATE PASSWORD"} <LockKeyhole size={15}/></button><button type="button" className="textbutton" onClick={()=>{setSent(false);setOtp("");setError("");setMessage("")}}>Change mobile number</button></form>}
 {message&&<div className="success">{message}</div>}{error&&<div className="error">{error}</div>}
 {onBack&&<button className="textbutton" onClick={onBack}><ArrowLeft size={14}/> Back to sign in</button>}
 </section>
}