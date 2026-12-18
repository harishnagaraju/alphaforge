package main

import (
 "encoding/base64"
 "net/http/httptest"
 "strings"
 "testing"
)

func TestBreezeCredentialEncryption(t *testing.T) {
 key:=make([]byte,32); for i:=range key { key[i]=byte(i+1) }
 enc,err:=encryptSecret(key,"broker-session-secret"); if err!=nil { t.Fatal(err) }
 if string(enc)=="broker-session-secret" { t.Fatal("plaintext secret") }
 got,err:=decryptSecret(key,enc); if err!=nil||got!="broker-session-secret" { t.Fatalf("decrypt: %q %v",got,err) }
 if _,err:=decryptSecret(make([]byte,32),enc); err==nil { t.Fatal("wrong key accepted") }
}
func TestBreezeEncryptionKeyRequires32Bytes(t *testing.T) {
 s:=&server{cfg:config{breezeEncryptionKey:base64.StdEncoding.EncodeToString(make([]byte,16))}}
 if _,err:=s.encryptionKey(); err==nil { t.Fatal("invalid key length accepted") }
}
func TestBreezeRateGuard(t *testing.T) {
 l:=&breezeLimiter{}; for i:=0;i<90;i++ { if !l.allow() { t.Fatalf("blocked request %d",i+1) } }
 if l.allow() { t.Fatal("request 91 should be blocked") }
}
func TestBreezeCallbackRejectsMissingSessionWithoutCaching(t *testing.T) {
 s:=&server{}
 req:=httptest.NewRequest("GET","/api/icici/auth/callback",nil)
 rec:=httptest.NewRecorder()
 s.breezeCallbackPage(rec,req)
 if rec.Code!=400 { t.Fatalf("status=%d",rec.Code) }
 if !strings.Contains(rec.Header().Get("Cache-Control"),"no-store") { t.Fatal("callback response must not be cached") }
}
func TestBreezeCallbackDoesNotExposeSessionWhenNonceCookieMissing(t *testing.T) {
 s:=&server{}
 req:=httptest.NewRequest("GET","/api/icici/auth/callback?API_Session=do-not-leak-this",nil)
 rec:=httptest.NewRecorder()
 s.breezeCallbackPage(rec,req)
 if rec.Code!=401 { t.Fatalf("status=%d",rec.Code) }
 if strings.Contains(rec.Body.String(),"do-not-leak-this") { t.Fatal("callback leaked API_Session") }
}
func TestBreezeCallbackAcceptsPOSTFormBeforeNonceValidation(t *testing.T) {
 s:=&server{}
 req:=httptest.NewRequest("POST","/api/icici/auth/callback",strings.NewReader("API_Session=post-session-value"))
 req.Header.Set("Content-Type","application/x-www-form-urlencoded")
 rec:=httptest.NewRecorder()
 s.breezeCallbackPage(rec,req)
 if rec.Code!=401 { t.Fatalf("expected nonce validation after parsing form, status=%d body=%s",rec.Code,rec.Body.String()) }
 if strings.Contains(rec.Body.String(),"post-session-value") { t.Fatal("callback leaked posted API_Session") }
}


func TestParseBreezeQuoteAcceptsDocumentedEnvelope(t *testing.T) {
 raw := []byte(`{"Success":[{"ltp":123.45,"ltt":"18-Dec-2026 10:15:00","open":120,"high":125,"low":119,"previous_close":121,"ltp_percent_change":2.02,"total_quantity_traded":"123456"}],"Status":200,"Error":null}`)
 q, err := parseBreezeQuote(raw)
 if err != nil { t.Fatal(err) }
 if q.LTP != 123.45 || q.Open != 120 || q.PreviousClose != 121 || q.Volume != "123456" {
  t.Fatalf("unexpected parsed quote: %+v", q)
 }
}
func TestParseBreezeQuoteRejectsProviderError(t *testing.T) {
 raw := []byte(`{"Success":[],"Status":401,"Error":"Unauthorized User"}`)
 if _, err := parseBreezeQuote(raw); err == nil { t.Fatal("provider error was accepted") }
}
func TestParseBreezeQuoteRejectsEmptySuccess(t *testing.T) {
 raw := []byte(`{"Success":[],"Status":200,"Error":null}`)
 if _, err := parseBreezeQuote(raw); err == nil { t.Fatal("empty quote was accepted") }
}
