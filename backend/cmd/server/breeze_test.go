package main
import("encoding/base64";"testing")
func TestBreezeCredentialEncryption(t *testing.T){key:=make([]byte,32);for i:=range key{key[i]=byte(i+1)};enc,err:=encryptSecret(key,"broker-session-secret");if err!=nil{t.Fatal(err)};if string(enc)=="broker-session-secret"{t.Fatal("plaintext secret")};got,err:=decryptSecret(key,enc);if err!=nil||got!="broker-session-secret"{t.Fatalf("decrypt: %q %v",got,err)};if _,err:=decryptSecret(make([]byte,32),enc);err==nil{t.Fatal("wrong key accepted")}}
func TestBreezeEncryptionKeyRequires32Bytes(t *testing.T){s:=&server{cfg:config{breezeEncryptionKey:base64.StdEncoding.EncodeToString(make([]byte,16))}};if _,err:=s.encryptionKey();err==nil{t.Fatal("invalid key length accepted")}}
func TestBreezeRateGuard(t *testing.T){l:=&breezeLimiter{};for i:=0;i<90;i++{if !l.allow(){t.Fatalf("blocked request %d",i+1)}};if l.allow(){t.Fatal("request 91 should be blocked")}}
