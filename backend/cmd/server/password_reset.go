package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

type passwordResetRequest struct {
	Email string `json:"email"`
	Token string `json:"token"`
	Password string `json:"password"`
}

func (s *server) requestPasswordReset(w http.ResponseWriter, r *http.Request) {
	if s.db == nil || s.cfg.smtpHost == "" || s.cfg.smtpFrom == "" || s.cfg.publicAppURL == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Password recovery is not configured. Contact the administrator."})
		return
	}
	var in passwordResetRequest
	if !decodeBody(w, r, &in) { return }
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if len(email) > 254 || !emailPattern.MatchString(email) {
		writeJSON(w, http.StatusOK, map[string]string{"message": "If an account exists for that email, password reset instructions will be sent."})
		return
	}
	var userID int64
	err := s.db.QueryRowContext(r.Context(), `SELECT id FROM users WHERE email=$1`, email).Scan(&userID)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"message": "If an account exists for that email, password reset instructions will be sent."})
		return
	}
	var recent bool
	_ = s.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM password_reset_tokens WHERE user_id=$1 AND created_at > NOW() - INTERVAL '60 seconds')`, userID).Scan(&recent)
	if recent {
		writeJSON(w, http.StatusOK, map[string]string{"message": "If an account exists for that email, password reset instructions will be sent."})
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create reset request"})
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	_, err = s.db.ExecContext(r.Context(), `DELETE FROM password_reset_tokens WHERE user_id=$1`, userID)
	if err == nil {
		_, err = s.db.ExecContext(r.Context(), `INSERT INTO password_reset_tokens(user_id, token_hash, expires_at) VALUES($1,$2,NOW()+INTERVAL '30 minutes')`, userID, sum[:])
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not create reset request"})
		return
	}
	resetURL := strings.TrimRight(s.cfg.publicAppURL, "/") + "/reset-password?token=" + url.QueryEscape(token)
	body := "A password reset was requested for your AlphaForge account.\r\n\r\nOpen this link within 30 minutes to choose a new password:\r\n" + resetURL + "\r\n\r\nIf you did not request this, you can ignore this email.\r\n"
	if err := s.sendResetEmail(email, "Reset your AlphaForge password", body); err != nil {
		_, _ = s.db.ExecContext(r.Context(), `DELETE FROM password_reset_tokens WHERE user_id=$1`, userID)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Could not send reset email. Please try again later."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "If an account exists for that email, password reset instructions will be sent."})
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	if s.db == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Password recovery is not configured"})
		return
	}
	var in passwordResetRequest
	if !decodeBody(w, r, &in) { return }
	if len(in.Token) < 32 || len(in.Token) > 128 || len(in.Password) < 12 || len(in.Password) > 128 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The reset link is invalid or expired, or the new password does not meet the requirements."})
		return
	}
	sum := sha256.Sum256([]byte(in.Token))
	var userID int64
	var stored []byte
	err := s.db.QueryRowContext(r.Context(), `SELECT user_id, token_hash FROM password_reset_tokens WHERE expires_at > NOW() AND token_hash=$1`, sum[:]).Scan(&userID, &stored)
	if err != nil || subtle.ConstantTimeCompare(sum[:], stored) != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The reset link is invalid or expired, or the new password does not meet the requirements."})
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not secure the new password"})
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not reset password"})
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(r.Context(), `UPDATE users SET password_hash=$1 WHERE id=$2`, hash, userID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not reset password"})
		return
	}
	affected, _ := result.RowsAffected()
	if affected != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The reset link is invalid or expired"})
		return
	}
	if _, err = tx.ExecContext(r.Context(), `DELETE FROM password_reset_tokens WHERE user_id=$1`, userID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not reset password"})
		return
	}
	if err = tx.Commit(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not reset password"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "Password updated. Please sign in with your new password."})
}

func (s *server) sendResetEmail(to, subject, body string) error {
	port := s.cfg.smtpPort
	if port == "" { port = "587" }
	addr := net.JoinHostPort(s.cfg.smtpHost, port)
	auth := smtp.PlainAuth("", s.cfg.smtpUsername, s.cfg.smtpPassword, s.cfg.smtpHost)
	msg := []byte("From: " + s.cfg.smtpFrom + "\r\nTo: " + to + "\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n" + body)
	if _, _, err := net.SplitHostPort(addr); err != nil { return fmt.Errorf("invalid SMTP address: %w", err) }
	return smtp.SendMail(addr, auth, s.cfg.smtpFrom, []string{to}, msg)
}

var _ = time.Minute
