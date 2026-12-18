package main

import (
 "context"
 "crypto/hmac"
 "crypto/sha256"
 "encoding/json"
 "fmt"
 "io"
 "net/http"\n "database/sql"
 "net/mail"
 "strings"
 "time"
)

type emailOTPRequest struct { Email string `json:"email"`; OTP string `json:"otp"`; Password string `json:"password"` }
func normalizeEmail(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
func emailOTPDigest(email, otp, secret string) []byte {
 mac:=hmac.New(sha256.New,[]byte(secret)); _,_=mac.Write([]byte("alphaforge-email-otp:"+email+":"+otp)); return mac.Sum(nil)
}
func (s *server) sendEmailOTP(ctx context.Context,to,otp,purpose string) error {
 if s.cfg.brevoAPIKey=="" || s.cfg.emailFrom=="" { return fmt.Errorf("email delivery is not configured") }
 body:=map[string]any{"sender":map[string]string{"name":defaultString(s.cfg.emailFromName,"AlphaForge"),"email":s.cfg.emailFrom},"to":[]map[string]string{{"email":to}},"subject":"Your AlphaForge verification code","textContent":fmt.Sprintf("Your AlphaForge %s code is %s. It expires in 5 minutes. If you did not request this, ignore this email.",purpose,otp)}
 raw,err:=json.Marshal(body); if err!=nil{return err}
 req,err:=http.NewRequestWithContext(ctx,http.MethodPost,"https://api.brevo.com/v3/smtp/email",strings.NewReader(string(raw))); if err!=nil{return err}
 req.Header.Set("api-key",s.cfg.brevoAPIKey); req.Header.Set("Content-Type","application/json")
 client:=s.httpClient; if client==nil {client=&http.Client{Timeout:12*time.Second}}
 resp,err:=client.Do(req); if err!=nil{return err}; defer resp.Body.Close()
 data,err:=io.ReadAll(io.LimitReader(resp.Body,32<<10)); if err!=nil{return err}
 if resp.StatusCode<200||resp.StatusCode>=300{return fmt.Errorf("email provider returned %s: %s",resp.Status,strings.TrimSpace(string(data)))}
 return nil
}
func validEmail(v string) bool { if len(v)>254{return false}; a,err:=mail.ParseAddress(v); return err==nil&&a.Address==v&&strings.Contains(a.Address,".") }
func (s *server) requestRegistrationEmailOTP(w http.ResponseWriter,r *http.Request) {
 generic:=map[string]string{"message":"If this email can be used, a verification code will be sent."}
 if s.db==nil||len(s.cfg.jwtSecret)<32||s.cfg.brevoAPIKey==""||s.cfg.emailFrom=="" {writeJSON(w,503,map[string]string{"error":"Email verification is not configured on the server"});return}
 var in emailOTPRequest; if !decodeBody(w,r,&in){return}; email:=normalizeEmail(in.Email)
 if !validEmail(email){writeJSON(w,400,map[string]string{"error":"Enter a valid email address"});return}
 var exists bool; _=s.db.QueryRowContext(r.Context(),`SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)`,email).Scan(&exists)
 if exists {writeJSON(w,200,generic);return}
 otp,err:=generateOTP();if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create verification code"});return}
 digest:=emailOTPDigest(email,otp,s.cfg.jwtSecret)
 var inserted string
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO email_verification_otps(email,otp_hash,expires_at,attempts,last_sent_at,window_started_at,daily_count)
 VALUES($1,$2,NOW()+INTERVAL '5 minutes',0,NOW(),NOW(),1)
 ON CONFLICT(email) DO UPDATE SET otp_hash=EXCLUDED.otp_hash,expires_at=EXCLUDED.expires_at,attempts=0,last_sent_at=NOW(),
 daily_count=CASE WHEN email_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN 1 ELSE email_verification_otps.daily_count+1 END,
 window_started_at=CASE WHEN email_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN NOW() ELSE email_verification_otps.window_started_at END
 WHERE email_verification_otps.last_sent_at<NOW()-INTERVAL '60 seconds'
 AND (email_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' OR email_verification_otps.daily_count<5)
 RETURNING email`,email,digest).Scan(&inserted)
 if err==sqlErrNoRows(){writeJSON(w,200,generic);return};if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create verification request"});return}
 if err=s.sendEmailOTP(r.Context(),email,otp,"registration");err!=nil{_,_=s.db.ExecContext(r.Context(),`DELETE FROM email_verification_otps WHERE email=$1`,email);writeJSON(w,503,map[string]string{"error":"Email provider could not deliver the verification code"});return}
 writeJSON(w,200,generic)
}
func sqlErrNoRows() error { return sql.ErrNoRows }
func (s *server) requestEmailPasswordResetOTP(w http.ResponseWriter,r *http.Request) {
 generic:=map[string]string{"message":"If this email is registered, a password recovery code will be sent."}
 if s.db==nil||len(s.cfg.jwtSecret)<32||s.cfg.brevoAPIKey==""||s.cfg.emailFrom==""{writeJSON(w,503,map[string]string{"error":"Email password recovery is not configured"});return}
 var in emailOTPRequest;if !decodeBody(w,r,&in){return};email:=normalizeEmail(in.Email)
 if !validEmail(email){writeJSON(w,200,generic);return}
 var id int64;if err:=s.db.QueryRowContext(r.Context(),`SELECT id FROM users WHERE email=$1`,email).Scan(&id);err!=nil{writeJSON(w,200,generic);return}
 otp,err:=generateOTP();if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create verification code"});return}
 digest:=emailOTPDigest(email,otp,s.cfg.jwtSecret);var inserted int64
 err=s.db.QueryRowContext(r.Context(),`INSERT INTO email_password_reset_otps(user_id,email,otp_hash,expires_at,attempts,last_sent_at,window_started_at,daily_count)
 VALUES($1,$2,$3,NOW()+INTERVAL '5 minutes',0,NOW(),NOW(),1)
 ON CONFLICT(user_id) DO UPDATE SET email=EXCLUDED.email,otp_hash=EXCLUDED.otp_hash,expires_at=EXCLUDED.expires_at,attempts=0,last_sent_at=NOW(),
 daily_count=CASE WHEN email_password_reset_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN 1 ELSE email_password_reset_otps.daily_count+1 END,
 window_started_at=CASE WHEN email_password_reset_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN NOW() ELSE email_password_reset_otps.window_started_at END
 WHERE email_password_reset_otps.last_sent_at<NOW()-INTERVAL '60 seconds'
 AND (email_password_reset_otps.window_started_at<NOW()-INTERVAL '24 hours' OR email_password_reset_otps.daily_count<5)
 RETURNING user_id`,id,email,digest).Scan(&inserted)
 if err==sql.ErrNoRows{writeJSON(w,200,generic);return};if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create recovery request"});return}
 if err=s.sendEmailOTP(r.Context(),email,otp,"password reset");err!=nil{_,_=s.db.ExecContext(r.Context(),`DELETE FROM email_password_reset_otps WHERE user_id=$1`,id);writeJSON(w,503,map[string]string{"error":"Email provider could not deliver the recovery code"});return}
 writeJSON(w,200,generic)
}
func (s *server) verifyEmailPasswordResetOTP(w http.ResponseWriter,r *http.Request) {
 if s.db==nil||len(s.cfg.jwtSecret)<32{writeJSON(w,503,map[string]string{"error":"Password recovery is not configured"});return}
 var in emailOTPRequest;if !decodeBody(w,r,&in){return};email:=normalizeEmail(in.Email)
 if !validEmail(email)||len(in.OTP)!=6||len(in.Password)<12||len(in.Password)>128{writeJSON(w,400,map[string]string{"error":"Invalid or expired OTP, or password does not meet the requirements."});return}
 var id int64;if err:=s.db.QueryRowContext(r.Context(),`SELECT id FROM users WHERE email=$1`,email).Scan(&id);err!=nil{writeJSON(w,400,map[string]string{"error":"Invalid or expired OTP"});return}
 tx,err:=s.db.BeginTx(r.Context(),nil);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not verify OTP"});return};defer tx.Rollback()
 var stored []byte;var attempts int
 err=tx.QueryRowContext(r.Context(),`SELECT otp_hash,attempts FROM email_password_reset_otps WHERE user_id=$1 AND email=$2 AND expires_at>NOW() FOR UPDATE`,id,email).Scan(&stored,&attempts)
 if err!=nil||attempts>=3{writeJSON(w,400,map[string]string{"error":"Invalid or expired OTP"});return}
 if !hmac.Equal(stored,emailOTPDigest(email,in.OTP,s.cfg.jwtSecret)){_,_=tx.ExecContext(r.Context(),`UPDATE email_password_reset_otps SET attempts=attempts+1 WHERE user_id=$1`,id);_=tx.Commit();writeJSON(w,400,map[string]string{"error":"Invalid or expired OTP"});return}
 hash,err:=hashPassword(in.Password);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not secure new password"});return}
 if _,err=tx.ExecContext(r.Context(),`UPDATE users SET password_hash=$1 WHERE id=$2`,hash,id);err!=nil{writeJSON(w,500,map[string]string{"error":"Could not update password"});return}
 if _,err=tx.ExecContext(r.Context(),`DELETE FROM email_password_reset_otps WHERE user_id=$1`,id);err!=nil{writeJSON(w,500,map[string]string{"error":"Could not complete password reset"});return}
 if err=tx.Commit();err!=nil{writeJSON(w,500,map[string]string{"error":"Could not complete password reset"});return}
 writeJSON(w,200,map[string]string{"message":"Password updated successfully. Please sign in with your new password."})
}
func (s *server) verifyRegistrationEmailOTP(w http.ResponseWriter,r *http.Request) {
 var in emailOTPRequest;if !decodeBody(w,r,&in){return};email:=normalizeEmail(in.Email)
 if !validEmail(email)||len(in.OTP)!=6{writeJSON(w,400,map[string]string{"error":"Invalid or expired verification code"});return}
 var stored []byte;var attempts int
 err:=s.db.QueryRowContext(r.Context(),`SELECT otp_hash,attempts FROM email_verification_otps WHERE email=$1 AND expires_at>NOW()`,email).Scan(&stored,&attempts)
 if err!=nil||attempts>=3||!hmac.Equal(stored,emailOTPDigest(email,in.OTP,s.cfg.jwtSecret)){writeJSON(w,400,map[string]string{"error":"Invalid or expired verification code"});return}
 writeJSON(w,200,map[string]string{"message":"Email verified. You can now create your account."})
}
