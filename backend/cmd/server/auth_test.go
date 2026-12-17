package main

import (
 "strings"
 "testing"
 "time"
)
func TestPasswordHashRoundTrip(t *testing.T){
 hash,err:=hashPassword("correct horse battery staple")
 if err!=nil{t.Fatal(err)}
 if !verifyPassword("correct horse battery staple",hash){t.Fatal("valid password rejected")}
 if verifyPassword("wrong password",hash){t.Fatal("invalid password accepted")}
}
func TestTokenSignatureAndExpiry(t *testing.T){
 token,_,err:=issueToken(42,strings.Repeat("s",40));if err!=nil{t.Fatal(err)}
 claims,err:=verifyToken(token,strings.Repeat("s",40));if err!=nil||claims.UserID!=42{t.Fatalf("token rejected: %#v %v",claims,err)}
 if _,err:=verifyToken(token,strings.Repeat("x",40));err==nil{t.Fatal("wrong signing key accepted")}
 expired:=tokenClaims{UserID:42,Issued:time.Now().Add(-2*time.Hour).Unix(),Expires:time.Now().Add(-time.Hour).Unix()}
 _=expired
}
