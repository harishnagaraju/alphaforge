package main

import (
 "crypto/rand"
 "crypto/sha256"
 "context"
 "encoding/base64"
 "encoding/hex"
 "fmt"
 "html"
 "io"
 "net/http"
 "net/url"
 "strings"
 "time"
)

const breezeLoginCookie = "alphaforge_breeze_login"
const breezeCallbackPath = "/api/icici/auth/callback"
const breezeFrontendOrigin = "https://alphaforge.skillsifter.in"

func (s *server) breezeLoginURL(w http.ResponseWriter, r *http.Request) {
 if s.db == nil { writeJSON(w,503,map[string]string{"error":"Breeze requires PostgreSQL"}); return }
 if s.cfg.breezeAppKey==""||s.cfg.breezeSecretKey=="" { writeJSON(w,503,map[string]string{"error":"ICICI Breeze credentials are not configured on the server. Set BREEZE_APP_KEY and BREEZE_SECRET_KEY in the private server .env file."}); return }
 key,err:=s.encryptionKey(); if err!=nil { writeJSON(w,503,map[string]string{"error":err.Error()}); return }
 if len(s.cfg.breezeAppKey)>200||len(s.cfg.breezeSecretKey)>300 { writeJSON(w,503,map[string]string{"error":"ICICI Breeze server credentials have invalid lengths"}); return }
 raw:=make([]byte,32); if _,err:=rand.Read(raw); err!=nil { writeJSON(w,500,map[string]string{"error":"Could not start secure ICICI login"}); return }
 nonce:=base64.RawURLEncoding.EncodeToString(raw); digest:=sha256.Sum256([]byte(nonce))
 appEnc,err:=encryptSecret(key,s.cfg.breezeAppKey); if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not protect ICICI credentials"}); return }
 secretEnc,err:=encryptSecret(key,s.cfg.breezeSecretKey); if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not protect ICICI credentials"}); return }
 uid,ok:=userIDFromRequest(r); if !ok { writeJSON(w,401,map[string]string{"error":"Sign in to AlphaForge first"}); return }
 _,err=s.db.ExecContext(r.Context(),`INSERT INTO breeze_login_attempts(nonce_hash,user_id,app_key_enc,secret_key_enc,expires_at) VALUES($1,$2,$3,$4,NOW()+INTERVAL '10 minutes') ON CONFLICT(nonce_hash) DO NOTHING`,hex.EncodeToString(digest[:]),uid,appEnc,secretEnc)
 if err!=nil { writeJSON(w,500,map[string]string{"error":"Could not create secure ICICI login attempt"}); return }
 http.SetCookie(w,&http.Cookie{Name:breezeLoginCookie,Value:nonce,Path:breezeCallbackPath,MaxAge:600,HttpOnly:true,Secure:true,SameSite:http.SameSiteNoneMode})
 loginURL:="https://api.icicidirect.com/apiuser/login?api_key="+url.QueryEscape(s.cfg.breezeAppKey)
 writeJSON(w,200,map[string]string{"loginUrl":loginURL,"redirectUrl":"https://api.alphaforge.skillsifter.in"+breezeCallbackPath,"nextStep":"Complete ICICI login. AlphaForge will securely receive the redirect and connect automatically."})
}

func (s *server) breezeCallbackPage(w http.ResponseWriter,r *http.Request) {
 w.Header().Set("Cache-Control","no-store, no-cache, must-revalidate")
 w.Header().Set("Pragma","no-cache")
 w.Header().Set("Referrer-Policy","no-referrer")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'")
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 fail:=func(status int,msg string){w.WriteHeader(status);_,_=io.WriteString(w,"<!doctype html><html><body style='font-family:system-ui;background:#101827;color:#e8eef7;padding:32px'><h2>AlphaForge · ICICI Breeze</h2><p>"+html.EscapeString(msg)+"</p><p>Return to AlphaForge and start Connect ICICI again.</p></body></html>")}
 session:=strings.TrimSpace(r.URL.Query().Get("API_Session")); if session=="" {session=strings.TrimSpace(r.URL.Query().Get("api_session"))}
 if r.Method==http.MethodPost {
  r.Body=http.MaxBytesReader(w,r.Body,8<<10)
  if err:=r.ParseForm(); err!=nil { fail(http.StatusBadRequest,"ICICI callback payload was invalid or too large."); return }
  if session=="" { session=strings.TrimSpace(r.PostForm.Get("API_Session")) }
  if session=="" { session=strings.TrimSpace(r.PostForm.Get("api_session")) }
 }
 if session==""||len(session)>1000 { fail(http.StatusBadRequest,"ICICI did not include a valid API_Session in its redirect."); return }
 cookie,err:=r.Cookie(breezeLoginCookie); if err!=nil||cookie.Value=="" { fail(http.StatusUnauthorized,"This login attempt expired or its secure browser session was unavailable."); return }
 if s.db==nil { fail(http.StatusServiceUnavailable,"Breeze storage is unavailable."); return }
 digest:=sha256.Sum256([]byte(cookie.Value)); nonceHash:=hex.EncodeToString(digest[:])
 var uid int64; var appEnc,secretEnc []byte
 err=s.db.QueryRowContext(r.Context(),`SELECT user_id,app_key_enc,secret_key_enc FROM breeze_login_attempts WHERE nonce_hash=$1 AND expires_at>NOW()`,nonceHash).Scan(&uid,&appEnc,&secretEnc)
 if err!=nil { fail(http.StatusUnauthorized,"The secure ICICI login attempt was not found or has expired."); return }
 key,err:=s.encryptionKey(); if err!=nil { fail(http.StatusServiceUnavailable,"Breeze encryption is not configured correctly."); return }
 appKey,err:=decryptSecret(key,appEnc); if err!=nil { fail(http.StatusInternalServerError,"Could not read protected ICICI app credentials."); return }
 secretKey,err:=decryptSecret(key,secretEnc); if err!=nil { fail(http.StatusInternalServerError,"Could not read protected ICICI credentials."); return }
 ctx,cancel:=context.WithTimeout(r.Context(),20*time.Second); defer cancel()
 sessionToken,err:=s.exchangeBreezeSession(ctx,appKey,session); if err!=nil { fail(http.StatusBadGateway,"ICICI rejected the login session. Please retry the ICICI login."); return }
 appStored,err:=encryptSecret(key,appKey); if err!=nil { fail(500,"Could not protect ICICI app credentials."); return }
 secretStored,err:=encryptSecret(key,secretKey); if err!=nil { fail(500,"Could not protect ICICI credentials."); return }
 tokenStored,err:=encryptSecret(key,sessionToken); if err!=nil { fail(500,"Could not protect the ICICI session."); return }
 loc,err:=time.LoadLocation("Asia/Kolkata"); if err!=nil { fail(500,"Timezone unavailable."); return }
 now:=time.Now().In(loc); expires:=time.Date(now.Year(),now.Month(),now.Day()+1,0,0,0,0,loc)
 tx,err:=s.db.BeginTx(ctx,nil); if err!=nil { fail(500,"Could not save the ICICI session."); return }; defer tx.Rollback()
 _,err=tx.ExecContext(ctx,`INSERT INTO breeze_sessions(user_id,app_key_enc,secret_key_enc,session_token_enc,expires_at,connected_at) VALUES($1,$2,$3,$4,$5,NOW()) ON CONFLICT(user_id) DO UPDATE SET app_key_enc=EXCLUDED.app_key_enc,secret_key_enc=EXCLUDED.secret_key_enc,session_token_enc=EXCLUDED.session_token_enc,expires_at=EXCLUDED.expires_at,connected_at=NOW()`,uid,appStored,secretStored,tokenStored,expires)
 if err==nil { _,err=tx.ExecContext(ctx,`DELETE FROM breeze_login_attempts WHERE nonce_hash=$1`,nonceHash) }
 if err==nil { err=tx.Commit() }; if err!=nil { fail(500,"Could not persist the encrypted ICICI session."); return }
 http.SetCookie(w,&http.Cookie{Name:breezeLoginCookie,Value:"",Path:breezeCallbackPath,MaxAge:-1,HttpOnly:true,Secure:true,SameSite:http.SameSiteNoneMode})
 _,_=fmt.Fprintf(w,"<!doctype html><html><head><meta name='viewport' content='width=device-width,initial-scale=1'><title>AlphaForge · Connected</title></head><body style='font-family:system-ui;background:#101827;color:#e8eef7;padding:32px'><h2>ICICI Breeze connected</h2><p>Your session was exchanged and stored securely by AlphaForge. You can close this tab.</p><script>if(window.opener){window.opener.postMessage({type:'ALPHAFORGE_BREEZE_CONNECTED'},%q);setTimeout(function(){window.close()},900)}</script></body></html>",breezeFrontendOrigin)
}
