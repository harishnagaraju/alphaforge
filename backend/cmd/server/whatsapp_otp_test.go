package main

import (
	"testing"
)

func TestValidPhoneE164(t *testing.T) {
	valid := []string{"+919876543210", "+14155552671", "+447911123456"}
	for _, phone := range valid {
		if !validPhone(phone) { t.Errorf("expected valid E.164 phone %q", phone) }
	}
	invalid := []string{"9876543210", "919876543210", "+0123456789", "+91 9876543210", "+123", "+12345678901234567"}
	for _, phone := range invalid {
		if validPhone(phone) { t.Errorf("expected invalid E.164 phone %q", phone) }
	}
}

func TestGenerateOTP(t *testing.T) {
	for i := 0; i < 100; i++ {
		otp, err := generateOTP()
		if err != nil { t.Fatal(err) }
		if len(otp) != 6 { t.Fatalf("OTP length = %d, want 6", len(otp)) }
		for _, r := range otp { if r < '0' || r > '9' { t.Fatalf("OTP contains non-digit: %q", otp) } }
	}
}

func TestOTPDigestsAreKeyedAndScoped(t *testing.T) {
	a := phoneOTPDigest("+919876543210", "123456", "secret-1")
	b := phoneOTPDigest("+919876543210", "123456", "secret-2")
	c := phoneOTPDigest("+919876543211", "123456", "secret-1")
	if string(a) == string(b) || string(a) == string(c) { t.Fatal("phone OTP digest must be keyed and phone-scoped") }
	x := passwordOTPDigest(1, "123456", "secret-1")
	y := passwordOTPDigest(2, "123456", "secret-1")
	if string(x) == string(y) { t.Fatal("password reset OTP digest must be user-scoped") }
}
