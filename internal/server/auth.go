package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type AuthManager struct {
	passcode string
	secret   []byte
}

func NewAuthManager(passcode string) *AuthManager {
	h := sha256.Sum256([]byte("loom_trace_hmac_v1:" + passcode))
	return &AuthManager{
		passcode: passcode,
		secret:   h[:],
	}
}

func (a *AuthManager) VerifyPasscode(input string) bool {
	if len(input) != len(a.passcode) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(input), []byte(a.passcode)) == 1
}

// IssueAdminToken issues a 365-day signed token for Web & WeChat Mini Program clients.
func (a *AuthManager) IssueAdminToken() (token string, expiresAt int64) {
	exp := time.Now().Add(365 * 24 * time.Hour).Unix()
	payload := fmt.Sprintf("admin:%d", exp)
	sig := a.sign(payload)
	raw := payload + ":" + sig
	return "lta_" + base64.RawURLEncoding.EncodeToString([]byte(raw)), exp
}

func (a *AuthManager) VerifyAdminToken(token string) bool {
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	// Also allow direct passcode for simple curl/automation convenience
	if a.VerifyPasscode(token) {
		return true
	}
	if !strings.HasPrefix(token, "lta_") {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, "lta_"))
	if err != nil {
		return false
	}
	parts := strings.Split(string(decoded), ":")
	if len(parts) != 3 || parts[0] != "admin" {
		return false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || exp < time.Now().Unix() {
		return false
	}
	expected := a.sign(parts[0] + ":" + parts[1])
	return hmac.Equal([]byte(parts[2]), []byte(expected))
}

func (a *AuthManager) sign(payload string) string {
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
