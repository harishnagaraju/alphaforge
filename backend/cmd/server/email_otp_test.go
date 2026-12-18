package main

import "testing"

func TestEmailOTPDigestIsKeyedAndScoped(t *testing.T) {
 a:=emailOTPDigest("trader@example.com","123456","secret-a")
 b:=emailOTPDigest("trader@example.com","123456","secret-b")
 c:=emailOTPDigest("other@example.com","123456","secret-a")
 if string(a)==string(b)||string(a)==string(c){t.Fatal("email OTP digest must be keyed and email-scoped")}
}
func TestValidEmail(t *testing.T) {
 for _,v:=range []string{"trader@example.com","name+alpha@company.co.in"}{if !validEmail(v){t.Errorf("expected valid email %q",v)}}
 for _,v:=range []string{"bad","no-at-sign.example.com","trader@","Trader <trader@example.com>"}{if validEmail(v){t.Errorf("expected invalid email %q",v)}}
}
