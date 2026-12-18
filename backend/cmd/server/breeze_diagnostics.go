package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net/http"
	"time"
)

// breezeDiagnostics reads only AlphaForge's local encrypted session record.
// It deliberately makes no request to ICICI and never returns credentials.
func (s *server) breezeDiagnostics(w http.ResponseWriter, r *http.Request) {
	uid, ok := userIDFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required"})
		return
	}
	var appEnc, secretEnc, tokenEnc []byte
	var expires time.Time
	err := s.db.QueryRowContext(r.Context(), `SELECT app_key_enc, secret_key_enc, session_token_enc, expires_at FROM breeze_sessions WHERE user_id=$1`, uid).
		Scan(&appEnc, &secretEnc, &tokenEnc, &expires)
	if err == sql.ErrNoRows {
		writeJSON(w, http.StatusOK, map[string]any{"connected": false, "storedSession": false, "checkedLocally": true, "iciciContacted": false})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not inspect the saved Breeze session"})
		return
	}
	result := map[string]any{
		"connected": expires.After(time.Now()),
		"storedSession": true,
		"checkedLocally": true,
		"iciciContacted": false,
		"expiresAt": expires.UTC().Format(time.RFC3339),
		"appKeyMatchesServerConfig": false,
		"secretKeyMatchesServerConfig": false,
		"sessionTokenDecryptable": false,
	}
	key, err := s.encryptionKey()
	if err != nil {
		result["diagnosticError"] = "Breeze encryption key is unavailable or invalid"
		writeJSON(w, http.StatusOK, result)
		return
	}
	app, appErr := decryptSecret(key, appEnc)
	secret, secretErr := decryptSecret(key, secretEnc)
	token, tokenErr := decryptSecret(key, tokenEnc)
	if appErr == nil {
		result["appKeyMatchesServerConfig"] = app == s.cfg.breezeAppKey
	}
	if secretErr == nil {
		result["secretKeyMatchesServerConfig"] = secret == s.cfg.breezeSecretKey
	}
	if tokenErr == nil && token != "" {
		result["sessionTokenDecryptable"] = true
		sum := sha256.Sum256([]byte(token))
		result["sessionTokenFingerprint"] = hex.EncodeToString(sum[:8])
		result["sessionTokenLength"] = len(token)
	}
	if appErr != nil || secretErr != nil || tokenErr != nil {
		result["diagnosticError"] = "One or more saved credentials could not be decrypted"
	}
	writeJSON(w, http.StatusOK, result)
}
