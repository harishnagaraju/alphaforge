package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type otpRequest struct {
	Phone string `json:"phone"`
	OTP string `json:"otp"`
	Password string `json:"password"`
}

var phoneE164Pattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

func normalizePhone(v string) string { return strings.TrimSpace(v) }
func validPhone(v string) bool { return phoneE164Pattern.MatchString(v) }

func generateOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil { return "", err }
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func phoneOTPDigest(phone, otp, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("alphaforge-phone-verification:" + phone + ":" + otp))
	return mac.Sum(nil)
}

func passwordOTPDigest(userID int64, otp, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(fmt.Sprintf("alphaforge-password-reset:%d:%s", userID, otp)))
	return mac.Sum(nil)
}

func (s *server) requestRegistrationPhoneOTP(w http.ResponseWriter, r *http.Request) {
	generic := map[string]string{"message": "If this number can be used, a verification code will be sent on WhatsApp."}
	if s.db == nil || len(s.cfg.jwtSecret) < 32 || s.cfg.whatsappToken == "" || s.cfg.whatsappPhoneNumberID == "" || s.cfg.whatsappTemplate == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp verification is not configured"})
		return
	}
	var in otpRequest
	if !decodeBody(w, r, &in) { return }
	phone := normalizePhone(in.Phone)
	if !validPhone(phone) { writeJSON(w, http.StatusOK, generic); return }
	var exists bool
	_ = s.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE phone_e164=$1)`, phone).Scan(&exists)
	if exists { writeJSON(w, http.StatusOK, generic); return }
	otp, err := generateOTP()
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create verification code"}); return }
	digest := phoneOTPDigest(phone, otp, s.cfg.jwtSecret)
	var inserted string
	err = s.db.QueryRowContext(r.Context(), `INSERT INTO phone_verification_otps(phone_e164,otp_hash,expires_at,attempts,last_sent_at,window_started_at,daily_count)
		VALUES($1,$2,NOW()+INTERVAL '5 minutes',0,NOW(),NOW(),1)
		ON CONFLICT(phone_e164) DO UPDATE SET otp_hash=EXCLUDED.otp_hash,expires_at=EXCLUDED.expires_at,attempts=0,last_sent_at=NOW(),
		daily_count=CASE WHEN phone_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN 1 ELSE phone_verification_otps.daily_count+1 END,
		window_started_at=CASE WHEN phone_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN NOW() ELSE phone_verification_otps.window_started_at END
		WHERE phone_verification_otps.last_sent_at<NOW()-INTERVAL '60 seconds'
		AND (phone_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' OR phone_verification_otps.daily_count<5)
		RETURNING phone_e164`, phone, digest).Scan(&inserted)
	if err == sql.ErrNoRows { writeJSON(w, http.StatusOK, generic); return }
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create verification request"}); return }
	if err = s.sendWhatsAppOTP(r.Context(), phone, otp); err != nil {
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM phone_verification_otps WHERE phone_e164=$1`, phone)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp could not deliver the verification code"})
		return
	}
	writeJSON(w, http.StatusOK, generic)
}

func (s *server) requestPasswordResetOTP(w http.ResponseWriter, r *http.Request) {
	generic := map[string]string{"message": "If this mobile number is registered, an OTP will be sent on WhatsApp."}
	if s.db == nil || len(s.cfg.jwtSecret) < 32 || s.cfg.whatsappToken == "" || s.cfg.whatsappPhoneNumberID == "" || s.cfg.whatsappTemplate == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp password recovery is not configured. Contact the administrator."})
		return
	}
	var in otpRequest
	if !decodeBody(w, r, &in) { return }
	phone := normalizePhone(in.Phone)
	if !validPhone(phone) { writeJSON(w, http.StatusOK, generic); return }
	var userID int64
	if err := s.db.QueryRowContext(r.Context(), `SELECT id FROM users WHERE phone_e164=$1`, phone).Scan(&userID); err != nil {
		writeJSON(w, http.StatusOK, generic)
		return
	}
	otp, err := generateOTP()
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create verification code"}); return }
	digest := passwordOTPDigest(userID, otp, s.cfg.jwtSecret)
	var inserted int64
	err = s.db.QueryRowContext(r.Context(), `INSERT INTO password_reset_otps(user_id,otp_hash,expires_at,attempts,last_sent_at,window_started_at,daily_count)
		VALUES($1,$2,NOW()+INTERVAL '5 minutes',0,NOW(),NOW(),1)
		ON CONFLICT(user_id) DO UPDATE SET otp_hash=EXCLUDED.otp_hash,expires_at=EXCLUDED.expires_at,attempts=0,last_sent_at=NOW(),
		daily_count=CASE WHEN password_reset_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN 1 ELSE password_reset_otps.daily_count+1 END,
		window_started_at=CASE WHEN password_reset_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN NOW() ELSE password_reset_otps.window_started_at END
		WHERE password_reset_otps.last_sent_at<NOW()-INTERVAL '60 seconds'
		AND (password_reset_otps.window_started_at<NOW()-INTERVAL '24 hours' OR password_reset_otps.daily_count<5)
		RETURNING user_id`, userID, digest).Scan(&inserted)
	if err == sql.ErrNoRows { writeJSON(w, http.StatusOK, generic); return }
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create verification request"}); return }
	if err = s.sendWhatsAppOTP(r.Context(), phone, otp); err != nil {
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM password_reset_otps WHERE user_id=$1`, userID)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp could not deliver the verification code. Please try again later."})
		return
	}
	writeJSON(w, http.StatusOK, generic)
}

func (s *server) verifyPasswordResetOTP(w http.ResponseWriter, r *http.Request) {
	if s.db == nil || len(s.cfg.jwtSecret) < 32 { writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Password recovery is not configured"}); return }
	var in otpRequest
	if !decodeBody(w, r, &in) { return }
	phone := normalizePhone(in.Phone)
	if !validPhone(phone) || len(in.OTP) != 6 || len(in.Password) < 12 || len(in.Password) > 128 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired OTP, or password does not meet the requirements."})
		return
	}
	var userID int64
	if err := s.db.QueryRowContext(r.Context(), `SELECT id FROM users WHERE phone_e164=$1`, phone).Scan(&userID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired OTP, or password does not meet the requirements."})
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not verify OTP"}); return }
	defer tx.Rollback()
	var stored []byte
	var attempts int
	err = tx.QueryRowContext(r.Context(), `SELECT otp_hash,attempts FROM password_reset_otps WHERE user_id=$1 AND expires_at>NOW() FOR UPDATE`, userID).Scan(&stored, &attempts)
	if err != nil || attempts >= 3 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired OTP, or password does not meet the requirements."})
		return
	}
	expected := passwordOTPDigest(userID, in.OTP, s.cfg.jwtSecret)
	if !hmac.Equal(stored, expected) {
		_, _ = tx.ExecContext(r.Context(), `UPDATE password_reset_otps SET attempts=attempts+1 WHERE user_id=$1`, userID)
		_ = tx.Commit()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired OTP, or password does not meet the requirements."})
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not secure new password"}); return }
	if _, err = tx.ExecContext(r.Context(), `UPDATE users SET password_hash=$1 WHERE id=$2`, hash, userID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not update password"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `DELETE FROM password_reset_otps WHERE user_id=$1`, userID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete password reset"})
		return
	}
	if err = tx.Commit(); err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete password reset"}); return }
	writeJSON(w, http.StatusOK, map[string]string{"message": "Password updated successfully. Please sign in with your new password."})
}

func (s *server) sendWhatsAppOTP(ctx context.Context, to, otp string) error {
	version := s.cfg.whatsappGraphVersion
	if version == "" { version = "v27.0" }
	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type": "individual",
		"to": strings.TrimPrefix(to, "+"),
		"type": "template",
		"template": map[string]any{
			"name": s.cfg.whatsappTemplate,
			"language": map[string]string{"code": defaultString(s.cfg.whatsappTemplateLanguage, "en_US")},
			"components": []any{
				map[string]any{"type": "body", "parameters": []any{map[string]string{"type": "text", "text": otp}}},
				map[string]any{"type": "button", "sub_type": "url", "index": "0", "parameters": []any{map[string]string{"type": "text", "text": otp}}},
			},
		},
	}
	raw, err := json.Marshal(payload)
	if err != nil { return err }
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+version+"/"+s.cfg.whatsappPhoneNumberID+"/messages", strings.NewReader(string(raw)))
	if err != nil { return err }
	req.Header.Set("Authorization", "Bearer "+s.cfg.whatsappToken)
	req.Header.Set("Content-Type", "application/json")
	client := s.httpClient
	if client == nil { client = &http.Client{Timeout: 12 * time.Second} }
	resp, err := client.Do(req)
	if err != nil { return err }
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil { return err }
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("WhatsApp Cloud API returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return nil
}


// requestPhoneLinkOTP starts verification for an authenticated account changing or
// adding its recovery phone. A phone already owned by another account is never sent an OTP.
func (s *server) requestPhoneLinkOTP(w http.ResponseWriter, r *http.Request) {
	if s.db == nil || len(s.cfg.jwtSecret) < 32 || s.cfg.whatsappToken == "" || s.cfg.whatsappPhoneNumberID == "" || s.cfg.whatsappTemplate == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp verification is not configured"})
		return
	}
	var in otpRequest
	if !decodeBody(w, r, &in) { return }
	phone := normalizePhone(in.Phone)
	if !validPhone(phone) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a valid mobile number in international format, such as +919876543210"})
		return
	}
	claims := r.Context().Value(authContextKey{}).(tokenClaims)
	var owner int64
	err := s.db.QueryRowContext(r.Context(), `SELECT id FROM users WHERE phone_e164=$1`, phone).Scan(&owner)
	if err == nil && owner != claims.UserID {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This mobile number is already linked to another account"})
		return
	}
	otp, err := generateOTP()
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create verification code"}); return }
	digest := phoneOTPDigest(phone, otp, s.cfg.jwtSecret)
	var inserted string
	err = s.db.QueryRowContext(r.Context(), `INSERT INTO phone_verification_otps(phone_e164,otp_hash,expires_at,attempts,last_sent_at,window_started_at,daily_count)
		VALUES($1,$2,NOW()+INTERVAL '5 minutes',0,NOW(),NOW(),1)
		ON CONFLICT(phone_e164) DO UPDATE SET otp_hash=EXCLUDED.otp_hash,expires_at=EXCLUDED.expires_at,attempts=0,last_sent_at=NOW(),
		daily_count=CASE WHEN phone_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN 1 ELSE phone_verification_otps.daily_count+1 END,
		window_started_at=CASE WHEN phone_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' THEN NOW() ELSE phone_verification_otps.window_started_at END
		WHERE phone_verification_otps.last_sent_at<NOW()-INTERVAL '60 seconds'
		AND (phone_verification_otps.window_started_at<NOW()-INTERVAL '24 hours' OR phone_verification_otps.daily_count<5)
		RETURNING phone_e164`, phone, digest).Scan(&inserted)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "Please wait 60 seconds before requesting another code. Daily limit is 5 codes."})
		return
	}
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create verification request"}); return }
	if err = s.sendWhatsAppOTP(r.Context(), phone, otp); err != nil {
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM phone_verification_otps WHERE phone_e164=$1`, phone)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "WhatsApp could not deliver the verification code"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "If the number is available, a verification code has been sent on WhatsApp. It expires in 5 minutes."})
}

// verifyPhoneLinkOTP consumes the OTP and links the verified number atomically.
func (s *server) verifyPhoneLinkOTP(w http.ResponseWriter, r *http.Request) {
	if s.db == nil || len(s.cfg.jwtSecret) < 32 {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Authentication is not configured"})
		return
	}
	var in otpRequest
	if !decodeBody(w, r, &in) { return }
	phone := normalizePhone(in.Phone)
	if !validPhone(phone) || len(in.OTP) != 6 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired verification code"})
		return
	}
	claims := r.Context().Value(authContextKey{}).(tokenClaims)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not verify mobile number"}); return }
	defer tx.Rollback()
	var stored []byte
	var attempts int
	err = tx.QueryRowContext(r.Context(), `SELECT otp_hash,attempts FROM phone_verification_otps WHERE phone_e164=$1 AND expires_at>NOW() FOR UPDATE`, phone).Scan(&stored, &attempts)
	if err != nil || attempts >= 3 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired verification code"})
		return
	}
	if !hmac.Equal(stored, phoneOTPDigest(phone, in.OTP, s.cfg.jwtSecret)) {
		_, _ = tx.ExecContext(r.Context(), `UPDATE phone_verification_otps SET attempts=attempts+1 WHERE phone_e164=$1`, phone)
		_ = tx.Commit()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid or expired verification code"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `UPDATE users SET phone_e164=$1 WHERE id=$2`, phone, claims.UserID); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This mobile number is already linked to another account"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `DELETE FROM phone_verification_otps WHERE phone_e164=$1`, phone); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete mobile verification"})
		return
	}
	if err = tx.Commit(); err != nil { writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not complete mobile verification"}); return }
	writeJSON(w, http.StatusOK, map[string]string{"message": "WhatsApp mobile number verified and linked to your account", "phone": phone})
}
