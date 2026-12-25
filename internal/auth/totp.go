package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriod = 30
	totpDigits = 6
	totpIssuer = "Keyway"
)

// GenerateTOTPSecret generates a cryptographically random 20-byte base32 secret.
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// TOTPURI builds an otpauth:// provisioning URI compatible with standard authenticator apps.
func TOTPURI(account, secret string) string {
	if account == "" {
		account = "owner"
	}
	label := url.PathEscape(totpIssuer + ":" + account)
	return fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=%s&algorithm=SHA1&digits=%d&period=%d",
		label, url.QueryEscape(secret), url.QueryEscape(totpIssuer), totpDigits, totpPeriod)
}

// VerifyTOTP checks a 6-digit RFC 6238 code against secret (±1 30s window) and
// enforces single-use anti-replay per secret on this Authenticator instance.
func (a *Authenticator) VerifyTOTP(secret, code string, now time.Time) bool {
	step, ok := verifyTOTPRaw(secret, code, now)
	if !ok {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if prev, used := a.totpUsed[secret]; used && step <= prev {
		return false
	}
	a.totpUsed[secret] = step
	return true
}

// VerifyTOTPStateless verifies a code without mutating anti-replay state (useful in tests/CLI).
func VerifyTOTPStateless(secret, code string, now time.Time) bool {
	_, ok := verifyTOTPRaw(secret, code, now)
	return ok
}

// GenerateTOTPCode computes the 6-digit TOTP code for secret at time now (for tests).
func GenerateTOTPCode(secret string, now time.Time) (string, error) {
	key, err := decodeBase32Secret(secret)
	if err != nil {
		return "", err
	}
	counter := uint64(now.Unix() / totpPeriod)
	return hotpCode(key, counter), nil
}

func verifyTOTPRaw(secret, code string, now time.Time) (uint64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return 0, false
	}
	key, err := decodeBase32Secret(secret)
	if err != nil || len(key) == 0 {
		return 0, false
	}
	counter := uint64(now.Unix() / totpPeriod)
	candidates := []uint64{counter, counter + 1}
	if counter > 0 {
		candidates = append([]uint64{counter - 1}, candidates...)
	}
	for _, c := range candidates {
		expected := hotpCode(key, c)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(code)) == 1 {
			return c, true
		}
	}
	return 0, false
}

func decodeBase32Secret(secret string) ([]byte, error) {
	clean := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
}

func hotpCode(key []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	h := mac.Sum(nil)
	offset := h[len(h)-1] & 0x0f
	val := (binary.BigEndian.Uint32(h[offset:offset+4]) & 0x7fffffff) % 1000000
	return fmt.Sprintf("%0*d", totpDigits, val)
}
