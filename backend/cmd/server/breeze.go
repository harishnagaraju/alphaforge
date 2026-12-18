package main

import (
 "bytes"
 "context"
 "crypto/aes"
 "crypto/cipher"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/base64"
 "encoding/json"
 "errors"
 "fmt"
 "html"
 "io"
 "net/http"
 "net/url"
 "strconv"
 "strings"
 "sync"
 "time"
)

const breezeBaseURL="https://api.icicidirect.com/breezeapi/api/v1"
type breezeCredentials struct{AppKey string;SecretKey string;SessionToken string}
type breezeLimiter struct{mu sync.Mutex;calls []time.Time}
func(l *breezeLimiter)allow()bool{l.mu.Lock();defer l.mu.Unlock();now:=time.Now();cut:=now.Add(-time.Minute);kept:=l.calls[:0];for _,t:=range l.calls{if t.After(cut){kept=append(kept,t)}};l.calls=kept;if len(l.calls)>=90{return false};l.calls=append(l.calls,now);return true}
func(s *server)encryptionKey()([]byte,error){key,err:=base64.StdEncoding.DecodeString(s.cfg.breezeEncryptionKey);if err!=nil||len(key)!=32{return nil,errors.New("BREEZE_ENCRYPTION_KEY must be base64 encoding of exactly 32 random bytes")};return key,nil}
func encryptSecret(key []byte,plain string)([]byte,error){block,err:=aes.NewCipher(key);if err!=nil{return nil,err};gcm,err:=cipher.NewGCM(block);if err!=nil{return nil,err};nonce:=make([]byte,gcm.NonceSize());if _,err:=rand.Read(nonce);err!=nil{return nil,err};return gcm.Seal(nonce,nonce,[]byte(plain),[]byte("alphaforge-breeze-v1")),nil}
func decryptSecret(key,encrypted []byte)(string,error){block,err:=aes.NewCipher(key);if err!=nil{return "",err};gcm,err:=cipher.NewGCM(block);if err!=nil{return "",err};if len(encrypted)<gcm.NonceSize(){return "",errors.New("invalid encrypted credential")};plain,err:=gcm.Open(nil,encrypted[:gcm.NonceSize()],encrypted[gcm.NonceSize():],[]byte("alphaforge-breeze-v1"));return string(plain),err}
func(s *server)currentBreezeCredentials(ctx context.Context,uid int64)(breezeCredentials,time.Time,error){
 var a,b,c []byte;var expires time.Time
 err:=s.db.QueryRowContext(ctx,`SELECT app_key_enc,secret_key_enc,session_token_enc,expires_at FROM breeze_sessions WHERE user_id=$1`,uid).Scan(&a,&b,&c,&expires);if err!=nil{return breezeCredentials{},time.Time{},err}
 if !time.Now().Before(expires){return breezeCredentials{},expires,errors.New("Breeze session expired; reconnect for today's session")}
 key,err:=s.encryptionKey();if err!=nil{return breezeCredentials{},expires,err}
 app,err:=decryptSecret(key,a);if err!=nil{return breezeCredentials{},expires,err};secret,err:=decryptSecret(key,b);if err!=nil{return breezeCredentials{},expires,err};token,err:=decryptSecret(key,c);if err!=nil{return breezeCredentials{},expires,err}
 return breezeCredentials{app,secret,token},expires,nil
}
func userIDFromRequest(r *http.Request)(int64,bool){claims,ok:=r.Context().Value(authContextKey{}).(tokenClaims);return claims.UserID,ok&&claims.UserID>0}
func(s *server)breezeLoginURLLegacy(w http.ResponseWriter,r *http.Request){var in struct{AppKey string `json:"appKey"`};if !decodeBody(w,r,&in){return};in.AppKey=strings.TrimSpace(in.AppKey);if in.AppKey==""||len(in.AppKey)>200{writeJSON(w,400,map[string]string{"error":"Valid Breeze App Key required"});return};writeJSON(w,200,map[string]string{"loginUrl":"https://api.icicidirect.com/apiuser/login?api_key="+urlQueryEscape(in.AppKey),"nextStep":"Complete ICICI login and OTP, then submit the returned API_Session to the authenticated session endpoint."})}
func urlQueryEscape(v string)string{return url.QueryEscape(v)}
func(s *server)connectBreeze(w http.ResponseWriter,r *http.Request){
 if s.cfg.breezeEncryptionKey==""{writeJSON(w,503,map[string]string{"error":"Breeze credential encryption is not configured"});return}
 var in struct{AppKey string `json:"appKey"`;SecretKey string `json:"secretKey"`;APISession string `json:"apiSession"`};if !decodeBody(w,r,&in){return}
 in.AppKey=strings.TrimSpace(in.AppKey);in.SecretKey=strings.TrimSpace(in.SecretKey);in.APISession=strings.TrimSpace(in.APISession)
 if in.AppKey==""||in.SecretKey==""||in.APISession==""||len(in.AppKey)>200||len(in.SecretKey)>300||len(in.APISession)>1000{writeJSON(w,400,map[string]string{"error":"App Key, Secret Key and API_Session are required"});return}
 key,err:=s.encryptionKey();if err!=nil{writeJSON(w,503,map[string]string{"error":err.Error()});return}
 token,err:=s.exchangeBreezeSession(r.Context(),in.AppKey,in.APISession);if err!=nil{writeJSON(w,502,map[string]string{"error":"ICICI Breeze session exchange failed; verify today's API_Session and App Key"});return}
 appEnc,err:=encryptSecret(key,in.AppKey);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not encrypt broker credentials"});return}
 secretEnc,err:=encryptSecret(key,in.SecretKey);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not encrypt broker credentials"});return}
 tokenEnc,err:=encryptSecret(key,token);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not encrypt broker session"});return}
 loc,err:=time.LoadLocation("Asia/Kolkata");if err!=nil{writeJSON(w,500,map[string]string{"error":"Timezone unavailable"});return}
 now:=time.Now().In(loc);expires:=time.Date(now.Year(),now.Month(),now.Day()+1,0,0,0,0,loc);uid,_:=userIDFromRequest(r)
 _,err=s.db.ExecContext(r.Context(),`INSERT INTO breeze_sessions(user_id,app_key_enc,secret_key_enc,session_token_enc,expires_at,connected_at) VALUES($1,$2,$3,$4,$5,NOW()) ON CONFLICT(user_id) DO UPDATE SET app_key_enc=EXCLUDED.app_key_enc,secret_key_enc=EXCLUDED.secret_key_enc,session_token_enc=EXCLUDED.session_token_enc,expires_at=EXCLUDED.expires_at,connected_at=NOW()`,uid,appEnc,secretEnc,tokenEnc,expires)
 if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not save encrypted Breeze session"});return};writeJSON(w,200,map[string]any{"connected":true,"provider":"ICICI Direct Breeze","expiresAt":expires.Format(time.RFC3339),"message":"Broker session encrypted and stored; reconnect after expiry or at the next trading day."})
}
func(s *server)exchangeBreezeSession(ctx context.Context,appKey,apiSession string)(string,error){
 payload,_:=json.Marshal(map[string]string{"SessionToken":apiSession,"AppKey":appKey})
 req,err:=http.NewRequestWithContext(ctx,http.MethodGet,breezeBaseURL+"/customerdetails",bytes.NewReader(payload));if err!=nil{return "",err};req.Header.Set("Content-Type","application/json")
 resp,err:=s.httpClient.Do(req);if err!=nil{return "",err};defer resp.Body.Close();data,err:=io.ReadAll(io.LimitReader(resp.Body,1<<20));if err!=nil{return "",err};if resp.StatusCode<200||resp.StatusCode>=300{return "",fmt.Errorf("Breeze HTTP %d",resp.StatusCode)}
 var result struct{Success struct{SessionToken string `json:"session_token"`} `json:"Success"`};if err=json.Unmarshal(data,&result);err!=nil{return "",err};if result.Success.SessionToken==""{return "",errors.New("session_token missing")};return result.Success.SessionToken,nil
}
func(s *server)breezeStatus(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);var expires time.Time;err:=s.db.QueryRowContext(r.Context(),`SELECT expires_at FROM breeze_sessions WHERE user_id=$1`,uid).Scan(&expires);if err==sql.ErrNoRows{writeJSON(w,200,map[string]any{"connected":false,"provider":"ICICI Direct Breeze"});return};if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read broker status"});return};writeJSON(w,200,map[string]any{"connected":time.Now().Before(expires),"expiresAt":expires.Format(time.RFC3339),"provider":"ICICI Direct Breeze"})}
func(s *server)disconnectBreeze(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);_,err:=s.db.ExecContext(r.Context(),`DELETE FROM breeze_sessions WHERE user_id=$1`,uid);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not disconnect Breeze"});return};writeJSON(w,200,map[string]bool{"disconnected":true})}
// ICICI's official SDK treats CustomerDetails.session_token as a base64
// encoded "user_id:session_key" value and sends that canonical value in
// X-SessionToken. Validate and re-encode it instead of trusting arbitrary text.
func breezeSessionHeaderToken(sessionToken string) (string, error) {
 decoded, err := base64.StdEncoding.DecodeString(sessionToken)
 if err != nil { return "", errors.New("Breeze session token has invalid encoding; reconnect ICICI") }
 parts := strings.SplitN(string(decoded), ":", 2)
 if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
  return "", errors.New("Breeze session token has invalid structure; reconnect ICICI")
 }
 return base64.StdEncoding.EncodeToString([]byte(parts[0] + ":" + parts[1])), nil
}

func(s *server)breezeRequest(ctx context.Context,c breezeCredentials,method,path string,payload []byte)([]byte,error){
 if s.breezeLimiter==nil{s.breezeLimiter=&breezeLimiter{}};if !s.breezeLimiter.allow(){return nil,errors.New("Breeze rate guard: retry shortly")}
 sessionHeader,err:=breezeSessionHeaderToken(c.SessionToken);if err!=nil{return nil,err}
 timestamp:=time.Now().UTC().Format("2006-01-02T15:04:05.000Z");sum:=sha256.Sum256([]byte(timestamp+string(payload)+c.SecretKey))
 req,err:=http.NewRequestWithContext(ctx,method,breezeBaseURL+path,bytes.NewReader(payload));if err!=nil{return nil,err}
 req.Header.Set("Content-Type","application/json");req.Header.Set("X-Checksum","token "+fmt.Sprintf("%x",sum));req.Header.Set("X-Timestamp",timestamp);req.Header.Set("X-AppKey",c.AppKey);req.Header.Set("X-SessionToken",sessionHeader)
 req.Header.Set("User-Agent","Mozilla/5.0 (Macintosh; Intel Mac OS X 10_5_8) AppleWebKit/534.50.2 (KHTML, like Gecko) Version/5.0.6 Safari/533.22.3")
 resp,err:=s.httpClient.Do(req);if err!=nil{return nil,err};defer resp.Body.Close();data,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil{return nil,err};if resp.StatusCode<200||resp.StatusCode>=300 {
  // Surface only ICICI's structured error field; never log or return request headers,
  // checksums, AppKey, SecretKey, or session tokens.
  var providerError struct { Error any `json:"Error"` }
  detail := ""
  if json.Unmarshal(data, &providerError) == nil && providerError.Error != nil {
   if b, marshalErr := json.Marshal(providerError.Error); marshalErr == nil {
    detail = string(b)
    if len(detail) > 300 { detail = detail[:300] }
   }
  }
  if detail != "" { return nil, fmt.Errorf("Breeze HTTP %d: ICICI error %s", resp.StatusCode, detail) }
  return nil, fmt.Errorf("Breeze HTTP %d: ICICI returned no structured error detail", resp.StatusCode)
}
 var envelope struct{Error any `json:"Error"`};if json.Unmarshal(data,&envelope)==nil&&envelope.Error!=nil{return nil,errors.New("Breeze returned an API error")};return data,nil
}
type breezeQuote struct{LTP float64 `json:"ltp"`;LastTradeTime string `json:"ltt"`;Open float64 `json:"open"`;High float64 `json:"high"`;Low float64 `json:"low"`;PreviousClose float64 `json:"previous_close"`;PercentChange float64 `json:"ltp_percent_change"`;Volume string `json:"total_quantity_traded"`}
func(s *server)breezeQuoteForUser(ctx context.Context,uid int64,symbol string)(breezeQuote,error){
 c,_,err:=s.currentBreezeCredentials(ctx,uid);if err!=nil{return breezeQuote{},err}
 payload,err:=json.Marshal(struct{StockCode string `json:"stock_code"`;ExchangeCode string `json:"exchange_code"`;ProductType string `json:"product_type"`}{symbol,"NSE","cash"});if err!=nil{return breezeQuote{},err}
 data,err:=s.breezeRequest(ctx,c,http.MethodGet,"/quotes",payload);if err!=nil{return breezeQuote{},err}
 var env struct{Success []breezeQuote `json:"Success"`};if err=json.Unmarshal(data,&env);err!=nil{return breezeQuote{},err};if len(env.Success)==0||env.Success[0].LTP<=0{return breezeQuote{},errors.New("Breeze returned no valid quote")};return env.Success[0],nil
}
func(s *server)getBreezeQuote(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);var in struct{Symbol string `json:"symbol"`;Exchange string `json:"exchange"`};if !decodeBody(w,r,&in){return};symbol,err:=normalizeSymbol(in.Symbol);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return};exchange:=strings.ToUpper(strings.TrimSpace(in.Exchange));if exchange!=""&&exchange!="NSE"{writeJSON(w,400,map[string]string{"error":"Breeze quote adapter currently supports NSE cash only"});return};q,err:=s.breezeQuoteForUser(r.Context(),uid,symbol);if err!=nil{writeJSON(w,502,map[string]string{"error":"Breeze quote unavailable: "+err.Error()});return};writeJSON(w,200,map[string]any{"provider":"ICICI Direct Breeze","symbol":symbol,"exchange":"NSE","ltp":q.LTP,"lastTradeTime":q.LastTradeTime,"open":q.Open,"high":q.High,"low":q.Low,"previousClose":q.PreviousClose,"changePercent":q.PercentChange,"volume":q.Volume,"receivedAt":time.Now().UTC().Format(time.RFC3339)})}
type paperOrderInput struct{Symbol string `json:"symbol"`;Side string `json:"side"`;Quantity float64 `json:"quantity"`;LimitPrice float64 `json:"limitPrice"`}
type paperOrder struct{ID int64 `json:"id"`;Symbol string `json:"symbol"`;Side string `json:"side"`;Quantity float64 `json:"quantity"`;LimitPrice float64 `json:"limitPrice"`;Status string `json:"status"`;FillPrice float64 `json:"fillPrice"`;CreatedAt string `json:"createdAt"`;FilledAt string `json:"filledAt"`}
func(s *server)listPaperOrders(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);rows,err:=s.db.QueryContext(r.Context(),`SELECT id,symbol,side,quantity::float8,limit_price::float8,status,COALESCE(fill_price,0)::float8,created_at::text,COALESCE(filled_at::text,'') FROM paper_orders WHERE user_id=$1 ORDER BY id DESC LIMIT 200`,uid);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not load paper orders"});return};defer rows.Close();out:=[]paperOrder{};for rows.Next(){var o paperOrder;if err:=rows.Scan(&o.ID,&o.Symbol,&o.Side,&o.Quantity,&o.LimitPrice,&o.Status,&o.FillPrice,&o.CreatedAt,&o.FilledAt);err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read paper orders"});return};out=append(out,o)};if err:=rows.Err();err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read paper orders"});return};writeJSON(w,200,map[string]any{"items":out,"count":len(out),"mode":"paper_only"})}
func(s *server)createPaperOrder(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);var in paperOrderInput;if !decodeBody(w,r,&in){return};symbol,err:=normalizeSymbol(in.Symbol);if err!=nil{writeJSON(w,400,map[string]string{"error":err.Error()});return};side:=strings.ToUpper(strings.TrimSpace(in.Side));if side!="BUY"&&side!="SELL"{writeJSON(w,400,map[string]string{"error":"side must be BUY or SELL"});return};if in.Quantity<=0||in.Quantity>10000000||in.LimitPrice<=0||in.LimitPrice>1e9{writeJSON(w,400,map[string]string{"error":"quantity and limitPrice must be positive and within bounds"});return}
 var o paperOrder;err=s.db.QueryRowContext(r.Context(),`INSERT INTO paper_orders(user_id,symbol,side,quantity,limit_price,status) VALUES($1,$2,$3,$4,$5,'OPEN') RETURNING id,symbol,side,quantity::float8,limit_price::float8,status,0::float8,created_at::text,'' `,uid,symbol,side,in.Quantity,in.LimitPrice).Scan(&o.ID,&o.Symbol,&o.Side,&o.Quantity,&o.LimitPrice,&o.Status,&o.FillPrice,&o.CreatedAt,&o.FilledAt);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not save paper order"});return};writeJSON(w,201,o)}
func(s *server)simulatePaperOrder(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeJSON(w,400,map[string]string{"error":"Invalid paper order ID"});return};var symbol,side,status string;var qty,limit float64
 err=s.db.QueryRowContext(r.Context(),`SELECT symbol,side,quantity::float8,limit_price::float8,status FROM paper_orders WHERE id=$1 AND user_id=$2`,id,uid).Scan(&symbol,&side,&qty,&limit,&status);if err==sql.ErrNoRows{writeJSON(w,404,map[string]string{"error":"Paper order not found"});return};if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not read paper order"});return};if status!="OPEN"{writeJSON(w,409,map[string]string{"error":"Only OPEN paper orders can be simulated"});return}
 q,err:=s.breezeQuoteForUser(r.Context(),uid,symbol);if err!=nil{writeJSON(w,502,map[string]string{"error":"A current Breeze quote is required: "+err.Error()});return};crossed:=(side=="BUY"&&q.LTP<=limit)||(side=="SELL"&&q.LTP>=limit);if !crossed{writeJSON(w,200,map[string]any{"filled":false,"status":"OPEN","ltp":q.LTP,"limitPrice":limit,"message":"Limit price not reached; paper order remains open."});return}
 res,err:=s.db.ExecContext(r.Context(),`UPDATE paper_orders SET status='FILLED',fill_price=$1,filled_at=NOW(),quote_ltp=$2 WHERE id=$3 AND user_id=$4 AND status='OPEN'`,limit,q.LTP,id,uid);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not record paper fill"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,409,map[string]string{"error":"Paper order changed; refresh and retry"});return};writeJSON(w,200,map[string]any{"filled":true,"status":"FILLED","fillPrice":limit,"quoteLTP":q.LTP,"quoteTime":q.LastTradeTime,"quantity":qty,"side":side,"symbol":symbol,"mode":"paper_only"})}
func(s *server)cancelPaperOrder(w http.ResponseWriter,r *http.Request){uid,_:=userIDFromRequest(r);id,err:=strconv.ParseInt(r.PathValue("id"),10,64);if err!=nil||id<=0{writeJSON(w,400,map[string]string{"error":"Invalid paper order ID"});return};res,err:=s.db.ExecContext(r.Context(),`UPDATE paper_orders SET status='CANCELLED' WHERE id=$1 AND user_id=$2 AND status='OPEN'`,id,uid);if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not cancel paper order"});return};n,_:=res.RowsAffected();if n==0{writeJSON(w,404,map[string]string{"error":"Open paper order not found"});return};writeJSON(w,200,map[string]bool{"cancelled":true})}

func(s *server)breezeCallbackPageLegacy(w http.ResponseWriter,r *http.Request){
 w.Header().Set("Cache-Control","no-store, no-cache, must-revalidate")
 w.Header().Set("Pragma","no-cache")
 w.Header().Set("Content-Security-Policy","default-src 'none'; style-src 'unsafe-inline'; form-action 'none'; base-uri 'none'")
 session:=strings.TrimSpace(r.URL.Query().Get("API_Session"))
 if session==""{session=strings.TrimSpace(r.URL.Query().Get("api_session"))}
 if r.Method==http.MethodPost{r.Body=http.MaxBytesReader(w,r.Body,8<<10);_ = r.ParseForm();if session==""{session=strings.TrimSpace(r.FormValue("API_Session"))};if session==""{session=strings.TrimSpace(r.FormValue("api_session"))}}
 w.Header().Set("Content-Type","text/html; charset=utf-8")
 if session==""{w.WriteHeader(http.StatusBadRequest);_,_=io.WriteString(w,"<!doctype html><html><body><h2>ICICI Breeze login callback</h2><p>No API_Session was received. Complete the ICICI login and OTP flow, then retry.</p></body></html>");return}
 _,_=io.WriteString(w,"<!doctype html><html><head><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><title>AlphaForge Breeze Login</title></head><body style=\"font-family:system-ui;max-width:680px;margin:48px auto;padding:20px;background:#101827;color:#e8eef7\"><h2>ICICI Breeze login received</h2><p>Copy this one-time API_Session and paste it into AlphaForge → Portfolio → Breeze connection. AlphaForge will exchange it for the session token. Do not share it.</p><input readonly style=\"width:100%;padding:12px;box-sizing:border-box\" value=\""+html.EscapeString(session)+"\"><p>This page does not store the API_Session. Close this tab after connecting.</p></body></html>")
}
