package main

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "log"
 "net/http"
 "os"
 "strings"
 "sync"
 "time"
)

type config struct { addr, frontendOrigin, openRouterKey, openRouterModel, databaseURL, jwtSecret, registrationInviteCode, breezeEncryptionKey, breezeAppKey, breezeSecretKey, whatsappToken, whatsappPhoneNumberID, whatsappTemplate, whatsappTemplateLanguage, whatsappGraphVersion, brevoAPIKey, emailFrom, emailFromName string }
func loadConfig() config {
 addr:=os.Getenv("ADDR"); if addr=="" {addr=":8080"}
 model:=os.Getenv("OPENROUTER_MODEL"); if model=="" {model="google/gemini-2.5-flash"}
 return config{addr:addr,frontendOrigin:os.Getenv("FRONTEND_ORIGIN"),openRouterKey:os.Getenv("OPENROUTER_API_KEY"),openRouterModel:model,databaseURL:os.Getenv("DATABASE_URL"),jwtSecret:os.Getenv("JWT_SECRET"),registrationInviteCode:os.Getenv("REGISTRATION_INVITE_CODE"),breezeEncryptionKey:os.Getenv("BREEZE_ENCRYPTION_KEY"),breezeAppKey:strings.TrimSpace(os.Getenv("BREEZE_APP_KEY")),breezeSecretKey:strings.TrimSpace(os.Getenv("BREEZE_SECRET_KEY")),whatsappToken:os.Getenv("WHATSAPP_ACCESS_TOKEN"),whatsappPhoneNumberID:os.Getenv("WHATSAPP_PHONE_NUMBER_ID"),whatsappTemplate:os.Getenv("WHATSAPP_OTP_TEMPLATE"),whatsappTemplateLanguage:os.Getenv("WHATSAPP_OTP_LANGUAGE"),whatsappGraphVersion:os.Getenv("WHATSAPP_GRAPH_VERSION"),brevoAPIKey:os.Getenv("BREVO_API_KEY"),emailFrom:os.Getenv("EMAIL_FROM"),emailFromName:os.Getenv("EMAIL_FROM_NAME") }
}
type server struct { cfg config; httpClient *http.Client; db *sql.DB; scannerMu sync.Mutex; scanner *scannerStore; breezeLimiter *breezeLimiter }
func(s *server)routes()http.Handler{
 mux:=http.NewServeMux()
 mux.HandleFunc("GET /health",s.health)
 mux.HandleFunc("GET /api/v1/status",s.status)
 mux.HandleFunc("GET /api/icici/auth/callback",s.breezeCallbackPage)
 mux.HandleFunc("POST /api/icici/auth/callback",s.breezeCallbackPage)
 mux.HandleFunc("POST /api/v1/research",s.research)
 mux.Handle("POST /api/v1/strategy/evaluate",s.authRequired(http.HandlerFunc(s.evaluateStrategy)))
 mux.HandleFunc("GET /api/v1/news",s.news)
 mux.HandleFunc("POST /api/v1/scanner/import",s.importBhavcopy)
 mux.HandleFunc("GET /api/v1/scanner",s.scan)
 mux.HandleFunc("POST /api/v1/auth/register",s.register)
 mux.HandleFunc("POST /api/v1/auth/login",s.login)
 mux.HandleFunc("POST /api/v1/auth/phone/verification/request",s.requestRegistrationPhoneOTP)
 mux.HandleFunc("POST /api/v1/auth/email/verification/request",s.requestRegistrationEmailOTP)
 mux.HandleFunc("POST /api/v1/auth/email/verification/verify",s.verifyRegistrationEmailOTP)
 mux.HandleFunc("POST /api/v1/auth/email/password-reset/otp/request",s.requestEmailPasswordResetOTP)
 mux.HandleFunc("POST /api/v1/auth/email/password-reset/otp/verify",s.verifyEmailPasswordResetOTP)
 mux.Handle("POST /api/v1/auth/phone/link/request",s.authRequired(http.HandlerFunc(s.requestPhoneLinkOTP)))
 mux.Handle("POST /api/v1/auth/phone/link/verify",s.authRequired(http.HandlerFunc(s.verifyPhoneLinkOTP)))
 mux.HandleFunc("POST /api/v1/auth/password-reset/otp/request",s.requestPasswordResetOTP)
 mux.HandleFunc("POST /api/v1/auth/password-reset/otp/verify",s.verifyPasswordResetOTP)
 mux.Handle("GET /api/v1/auth/me",s.authRequired(http.HandlerFunc(s.me)))
 mux.Handle("POST /api/v1/broker/breeze/login-url",s.authRequired(http.HandlerFunc(s.breezeLoginURL)))
 mux.Handle("GET /api/v1/broker/breeze/status",s.authRequired(http.HandlerFunc(s.breezeStatus)))
 mux.Handle("GET /api/v1/broker/breeze/diagnostics",s.authRequired(http.HandlerFunc(s.breezeDiagnostics)))
 mux.Handle("DELETE /api/v1/broker/breeze/session",s.authRequired(http.HandlerFunc(s.disconnectBreeze)))
 mux.Handle("POST /api/v1/broker/breeze/quote",s.authRequired(http.HandlerFunc(s.getBreezeQuote)))
 mux.Handle("GET /api/v1/broker/breeze/portfolio",s.authRequired(http.HandlerFunc(s.getBreezePortfolio)))
 mux.Handle("GET /api/v1/paper/orders",s.authRequired(http.HandlerFunc(s.listPaperOrders)))
 mux.Handle("POST /api/v1/paper/orders",s.authRequired(http.HandlerFunc(s.createPaperOrder)))
 mux.Handle("POST /api/v1/paper/orders/{id}/simulate",s.authRequired(http.HandlerFunc(s.simulatePaperOrder)))
 mux.Handle("DELETE /api/v1/paper/orders/{id}",s.authRequired(http.HandlerFunc(s.cancelPaperOrder)))
 mux.Handle("GET /api/v1/portfolio/holdings",s.authRequired(http.HandlerFunc(s.listHoldings)))
 mux.Handle("POST /api/v1/portfolio/holdings",s.authRequired(http.HandlerFunc(s.createHolding)))
 mux.Handle("DELETE /api/v1/portfolio/holdings/{id}",s.authRequired(http.HandlerFunc(s.deleteHolding)))
 mux.Handle("GET /api/v1/portfolio/alerts",s.authRequired(http.HandlerFunc(s.listAlerts)))
 mux.Handle("POST /api/v1/portfolio/alerts",s.authRequired(http.HandlerFunc(s.createAlert)))
 mux.Handle("PATCH /api/v1/portfolio/alerts/{id}",s.authRequired(http.HandlerFunc(s.updateAlert)))
 mux.Handle("DELETE /api/v1/portfolio/alerts/{id}",s.authRequired(http.HandlerFunc(s.deleteAlert)))
 return s.cors(mux)
}
func(s *server)cors(next http.Handler)http.Handler{return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
 origin:=r.Header.Get("Origin")
 if origin!=""&&(s.cfg.frontendOrigin==""||origin==s.cfg.frontendOrigin){w.Header().Set("Access-Control-Allow-Origin",origin);w.Header().Set("Access-Control-Allow-Credentials","true");w.Header().Set("Vary","Origin");w.Header().Set("Access-Control-Allow-Headers","Authorization, Content-Type, X-Registration-Invite");w.Header().Set("Access-Control-Allow-Methods","GET, POST, PATCH, DELETE, OPTIONS")}
 if r.Method==http.MethodOptions{w.WriteHeader(http.StatusNoContent);return};next.ServeHTTP(w,r)
})}
func writeJSON(w http.ResponseWriter,status int,value any){w.Header().Set("Content-Type","application/json; charset=utf-8");w.WriteHeader(status);_ = json.NewEncoder(w).Encode(value)}
func(s *server)health(w http.ResponseWriter,_ *http.Request){writeJSON(w,200,map[string]any{"ok":true,"service":"alphaforge-api","database":s.db!=nil})}
func brokerModuleStatus(s *server)string{if s.db==nil{return "requires_postgresql"};if s.cfg.breezeEncryptionKey==""{return "requires_breeze_encryption_key"};if s.cfg.breezeAppKey==""||s.cfg.breezeSecretKey==""{return "requires_breeze_app_credentials"};return "available"}
func(s *server)status(w http.ResponseWriter,_ *http.Request){
 storage:="memory";if s.db!=nil{storage="postgresql"}
 writeJSON(w,200,map[string]any{"service":"AlphaForge","apiVersion":"v1","aiConfigured":s.cfg.openRouterKey!="","storage":storage,"modules":map[string]string{"research":"available","news":"available","historicalScanner":"available","portfolio":portfolioModuleStatus(s.db),"authentication":authModuleStatus(s), "paperTrading":"available","brokerIntegration":brokerModuleStatus(s),"liveNSE":"deferred"}})
}
type researchRequest struct{Symbol string `json:"symbol"`;Exchange string `json:"exchange"`;ScanData string `json:"scanData"`;Question string `json:"question"`}
func(s *server)research(w http.ResponseWriter,r *http.Request){
 var req researchRequest
 if err:=json.NewDecoder(http.MaxBytesReader(w,r.Body,1<<20)).Decode(&req);err!=nil{writeJSON(w,400,map[string]string{"error":"Invalid JSON request"});return}
 req.Symbol=strings.ToUpper(strings.TrimSpace(req.Symbol))
 if req.Symbol==""||len(req.Symbol)>30{writeJSON(w,400,map[string]string{"error":"A valid NSE symbol is required"});return}
 if s.cfg.openRouterKey==""{writeJSON(w,503,map[string]string{"error":"AI provider is not configured. Set OPENROUTER_API_KEY on the server."});return}
 prompt:="Research the Indian listed equity "+req.Symbol+" on "+defaultString(req.Exchange,"NSE")+". Use only the supplied context; do not invent live prices, financial results, news, or filings. Separate verified facts from inference, discuss business/technical/risk factors, identify missing data, and finish with a neutral watchlist checklist, not a buy/sell instruction.\nScan context: "+req.ScanData+"\nUser question: "+req.Question
 body:=map[string]any{"model":s.cfg.openRouterModel,"temperature":0.2,"max_tokens":1800,"messages":[]map[string]string{{"role":"system","content":"You are AlphaForge, a cautious Indian equity research assistant. Never fabricate data. Clearly label uncertainty."},{"role":"user","content":prompt}}}
 raw,_:=json.Marshal(body);ctx,cancel:=context.WithTimeout(r.Context(),35*time.Second);defer cancel()
 upstream,err:=http.NewRequestWithContext(ctx,http.MethodPost,"https://openrouter.ai/api/v1/chat/completions",bytes.NewReader(raw));if err!=nil{writeJSON(w,500,map[string]string{"error":"Could not create AI request"});return}
 upstream.Header.Set("Authorization","Bearer "+s.cfg.openRouterKey);upstream.Header.Set("Content-Type","application/json")
 resp,err:=s.httpClient.Do(upstream);if err!=nil{writeJSON(w,502,map[string]string{"error":"AI provider request failed"});return};defer resp.Body.Close()
 data,err:=io.ReadAll(io.LimitReader(resp.Body,2<<20));if err!=nil{writeJSON(w,502,map[string]string{"error":"Could not read AI response"});return}
 if resp.StatusCode<200||resp.StatusCode>=300{writeJSON(w,502,map[string]string{"error":"AI provider rejected the request","providerStatus":resp.Status});return}
 var result struct{Choices []struct{Message struct{Content string `json:"content"`} `json:"message"`} `json:"choices"`}
 if err:=json.Unmarshal(data,&result);err!=nil||len(result.Choices)==0||strings.TrimSpace(result.Choices[0].Message.Content)==""{writeJSON(w,502,map[string]string{"error":"AI provider returned an unexpected response"});return}
 writeJSON(w,200,map[string]any{"symbol":req.Symbol,"provider":"openrouter","model":s.cfg.openRouterModel,"analysis":result.Choices[0].Message.Content})
}
func defaultString(v,fallback string)string{if strings.TrimSpace(v)==""{return fallback};return v}
func(s *server)news(w http.ResponseWriter,r *http.Request){serveNews(w,r)}
func main(){
 cfg:=loadConfig();ctx:=context.Background()
 db,err:=openDatabase(ctx,cfg.databaseURL);if err!=nil{log.Fatalf("PostgreSQL initialization failed: %v",err)}
 s:=&server{cfg:cfg,httpClient:&http.Client{Timeout:35*time.Second},db:db,breezeLimiter:&breezeLimiter{}}
 if db!=nil{
  rows,loadErr:=loadBhavcopyRows(ctx,db);if loadErr!=nil{log.Fatalf("load historical scanner data: %v",loadErr)}
  store:=newScannerStore();for _,row:=range rows{if store.days[row.Date]==nil{store.days[row.Date]=map[string]bhavcopyRow{}};store.days[row.Date][row.Symbol]=row};s.scanner=store
  log.Printf("PostgreSQL connected; restored %d historical bhavcopy rows",len(rows))
 }
 httpServer:=&http.Server{Addr:cfg.addr,Handler:s.routes(),ReadHeaderTimeout:5*time.Second,ReadTimeout:15*time.Second,WriteTimeout:45*time.Second,IdleTimeout:60*time.Second}
 log.Printf("AlphaForge API listening on %s",cfg.addr)
 if err:=httpServer.ListenAndServe();err!=nil&&!errors.Is(err,http.ErrServerClosed){log.Fatal(err)}
}
