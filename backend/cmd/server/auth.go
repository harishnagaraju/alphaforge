package main

import (
 "context"
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/json"
 "errors"
 "fmt"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
)

type tokenClaims struct { UserID int64 `json:"sub"`; Expires int64 `json:"exp"`; Issued int64 `json:"iat"` }
type authRequest struct { Email string `json:"email"`; Password string `json:"password"`; Phone string `json:"phone"`; PhoneOTP string `json:"phoneOtp"`; EmailOTP string `json:"emailOtp"` }
var emailPattern=regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
const passwordIterations=310000

func authModuleStatus(s *server) string {
 if s.db==nil{return "requires_postgresql"}
 if len(s.cfg.jwtSecret)<32{return "requires_jwt_secret_32_chars"}
 return "available"
}
func (s *server) authRequired(next http.Handler) http.Handler {
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if s.db==nil||len(s.cfg.jwtSecret)<32{writeJSON(w,http.StatusServiceUnavailable,map[string]string{"error":"Authentication is not configured. PostgreSQL and a JWT_SECRET of at least 32 characters are required."});return}
  raw:=strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"),"Bearer "))
  claims,err:=verifyToken(raw,s.cfg.jwtSecret)
  if err!=nil{writeJSON(w,http.StatusUnauthorized,map[string]string{"error":"Valid bearer token required"});return}
  next.ServeHTTP(w,r.WithContext(context.WithValue(r.Context(),authContextKey{},claims)))
 })
}
func (s *server) register(w http.ResponseWriter,r *http.Request){
 if s.db==nil||len(s.cfg.jwtSecret)<32{writeJSON(w,503,map[string]string{"error":"Authentication requires PostgreSQL and JWT_SECRET (minimum 32 characters)"});return}
 if s.cfg.registrationInviteCode==""||!hmac.Equal([]byte(r.Header.Get("X-Registration-Invite")),[]byte(s.cfg.registrationInviteCode)){writeJSON(w,403,map[string]string{"error":"Registration is closed or invite code is invalid"});return}
 var in authRequest;if !decodeBody(w,r,&in){return}
 email:=strings.ToLower(strings.TrimSpace(in.Email))
 phone:=normalizePhone(in.Phone)
 if len(email)>254||!emailPattern.MatchString(email)||len(in.Password)<12||len(in.Password)>128||((in.EmailOTP=="")&&(!validPhone(phone)||len(in.PhoneOTP)!=6))||((in.EmailOTP!="")&&(len(in.EmailOTP)!=6)){writeJSON(w,400,map[string]string{"error":"Provide a valid email, a verified email OTP or WhatsApp phone OTP, and a password of 12-128 characters"});return}
 hash,err:=hashPassword(in.Password);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not secure password"});return}
 tx,txErr:=s.db.BeginTx(r.Context(),nil);if txErr!=nil{writeJSON(w,500,map[string]string{"error":"Could not create account"});return};defer tx.Rollback()
 var otpHash []byte;var attempts int
 if in.EmailOTP!="" {
  txErr=tx.QueryRowContext(r.Context(),`SELECT otp_hash,attempts FROM email_verification_otps WHERE email=$1 AND expires_at>NOW() FOR UPDATE`,email).Scan(&otpHash,&attempts)
  if txErr!=nil||attempts>=3||!hmac.Equal(otpHash,emailOTPDigest(email,in.EmailOTP,s.cfg.jwtSecret)){if txErr==nil&&attempts<3{_,_=tx.ExecContext(r.Context(),`UPDATE email_verification_otps SET attempts=attempts+1 WHERE email=$1`,email);_=tx.Commit()};writeJSON(w,400,map[string]string{"error":"Email verification code is invalid or expired"});return}
 } else {
  txErr=tx.QueryRowContext(r.Context(),`SELECT otp_hash,attempts FROM phone_verification_otps WHERE phone_e164=$1 AND expires_at>NOW() FOR UPDATE`,phone).Scan(&otpHash,&attempts)
  if txErr!=nil||attempts>=3||!hmac.Equal(otpHash,phoneOTPDigest(phone,in.PhoneOTP,s.cfg.jwtSecret)){if txErr==nil&&attempts<3{_,_=tx.ExecContext(r.Context(),`UPDATE phone_verification_otps SET attempts=attempts+1 WHERE phone_e164=$1`,phone);_=tx.Commit()};writeJSON(w,400,map[string]string{"error":"Mobile verification code is invalid or expired"});return}
 }
 var id int64
 txErr=tx.QueryRowContext(r.Context(),`INSERT INTO users(email,password_hash,phone_e164) VALUES($1,$2,NULLIF($3,'')) RETURNING id`,email,hash,phone).Scan(&id)
 if txErr!=nil{writeJSON(w,409,map[string]string{"error":"Account could not be created; email or mobile number may already be registered"});return}
 if in.EmailOTP!="" { _,txErr=tx.ExecContext(r.Context(),`DELETE FROM email_verification_otps WHERE email=$1`,email) } else { _,txErr=tx.ExecContext(r.Context(),`DELETE FROM phone_verification_otps WHERE phone_e164=$1`,phone) }; if txErr!=nil{writeJSON(w,500,map[string]string{"error":"Could not complete verification"});return}
 if txErr=tx.Commit();txErr!=nil{writeJSON(w,500,map[string]string{"error":"Could not create account"});return}
 token,expires,err:=issueToken(id,s.cfg.jwtSecret);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create session"});return}
 writeJSON(w,201,map[string]any{"token":token,"tokenType":"Bearer","expiresAt":expires,"user":map[string]any{"id":id,"email":email,"phone":phone}})
}
func (s *server) login(w http.ResponseWriter,r *http.Request){
 if s.db==nil||len(s.cfg.jwtSecret)<32{writeJSON(w,503,map[string]string{"error":"Authentication is not configured"});return}
 var in authRequest;if !decodeBody(w,r,&in){return}
 email:=strings.ToLower(strings.TrimSpace(in.Email));if len(email)>254||!emailPattern.MatchString(email)||len(in.Password)==0||len(in.Password)>128{writeJSON(w,401,map[string]string{"error":"Invalid email or password"});return};var id int64;var stored string
 err:=s.db.QueryRowContext(r.Context(),`SELECT id,password_hash FROM users WHERE email=$1`,email).Scan(&id,&stored)
 valid:=err==nil&&verifyPassword(in.Password,stored)
 if !valid{writeJSON(w,401,map[string]string{"error":"Invalid email or password"});return}
 token,expires,err:=issueToken(id,s.cfg.jwtSecret);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create session"});return}
 writeJSON(w,200,map[string]any{"token":token,"tokenType":"Bearer","expiresAt":expires,"user":map[string]any{"id":id,"email":email}})
}
func (s *server) me(w http.ResponseWriter,r *http.Request){
 claims:=r.Context().Value(authContextKey{}).(tokenClaims);var email,phone string
 if err:=s.db.QueryRowContext(r.Context(),`SELECT email,COALESCE(phone_e164,'') FROM users WHERE id=$1`,claims.UserID).Scan(&email,&phone);err!=nil{writeJSON(w,401,map[string]string{"error":"Account no longer exists"});return}
 writeJSON(w,200,map[string]any{"id":claims.UserID,"email":email,"phone":phone})
}
func issueToken(id int64,secret string)(string,int64,error){
 now:=time.Now().UTC();claims:=tokenClaims{UserID:id,Issued:now.Unix(),Expires:now.Add(12*time.Hour).Unix()}
 header,_:=json.Marshal(map[string]string{"alg":"HS256","typ":"JWT"});payload,err:=json.Marshal(claims);if err!=nil{return "",0,err}
 unsigned:=base64.RawURLEncoding.EncodeToString(header)+"."+base64.RawURLEncoding.EncodeToString(payload)
 mac:=hmac.New(sha256.New,[]byte(secret));_,_=mac.Write([]byte(unsigned))
 return unsigned+"."+base64.RawURLEncoding.EncodeToString(mac.Sum(nil)),claims.Expires,nil
}
func verifyToken(token,secret string)(tokenClaims,error){
 var claims tokenClaims;parts:=strings.Split(token,".");if len(parts)!=3{return claims,errors.New("malformed token")}
 headerBytes,err:=base64.RawURLEncoding.DecodeString(parts[0]);if err!=nil{return claims,err}
 var header struct{Alg string `json:"alg"`;Typ string `json:"typ"`}
 if err=json.Unmarshal(headerBytes,&header);err!=nil||header.Alg!="HS256"||header.Typ!="JWT"{return claims,errors.New("unsupported token header")}
 unsigned:=parts[0]+"."+parts[1];sig,err:=base64.RawURLEncoding.DecodeString(parts[2]);if err!=nil{return claims,err}
 mac:=hmac.New(sha256.New,[]byte(secret));_,_=mac.Write([]byte(unsigned));if !hmac.Equal(sig,mac.Sum(nil)){return claims,errors.New("invalid signature")}
 payload,err:=base64.RawURLEncoding.DecodeString(parts[1]);if err!=nil{return claims,err}
 if err=json.Unmarshal(payload,&claims);err!=nil{return claims,err}
 now:=time.Now().Unix();if claims.UserID<=0||claims.Expires<=now||claims.Issued>now+60{return tokenClaims{},errors.New("expired or invalid claims")}
 return claims,nil
}
func hashPassword(password string)(string,error){
 salt:=make([]byte,16);if _,err:=rand.Read(salt);err!=nil{return "",err}
 derived:=pbkdf2SHA256([]byte(password),salt,passwordIterations,32)
 return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s",passwordIterations,base64.RawStdEncoding.EncodeToString(salt),base64.RawStdEncoding.EncodeToString(derived)),nil
}
func verifyPassword(password,encoded string)bool{
 parts:=strings.Split(encoded,"$");if len(parts)!=4||parts[0]!="pbkdf2-sha256"{return false}
 iterations,err:=strconv.Atoi(parts[1]);if err!=nil||iterations<100000||iterations>1000000{return false}
 salt,err:=base64.RawStdEncoding.DecodeString(parts[2]);if err!=nil||len(salt)<16{return false}
 expected,err:=base64.RawStdEncoding.DecodeString(parts[3]);if err!=nil||len(expected)!=32{return false}
 actual:=pbkdf2SHA256([]byte(password),salt,iterations,len(expected));return hmac.Equal(actual,expected)
}
func pbkdf2SHA256(password,salt []byte,iterations,keyLen int)[]byte{
 hLen:=sha256.Size;blocks:=(keyLen+hLen-1)/hLen;out:=make([]byte,0,blocks*hLen)
 for block:=1;block<=blocks;block++{
  msg:=make([]byte,len(salt)+4);copy(msg,salt);msg[len(salt)]=byte(block>>24);msg[len(salt)+1]=byte(block>>16);msg[len(salt)+2]=byte(block>>8);msg[len(salt)+3]=byte(block)
  mac:=hmac.New(sha256.New,password);_,_=mac.Write(msg);u:=mac.Sum(nil);t:=append([]byte(nil),u...)
  for i:=1;i<iterations;i++{mac=hmac.New(sha256.New,password);_,_=mac.Write(u);u=mac.Sum(nil);for j:=range t{t[j]^=u[j]}}
  out=append(out,t...)
 }
 return out[:keyLen]
}
