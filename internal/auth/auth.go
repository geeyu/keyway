package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	bcryptMaxBytes    = 72
	dummyPasswordHash = "$2a$10$d2yql/LCIBoPfN3skgZhW.Nb5TDZ4UOKEJAsQWyZ7i/nP4bOlnSq6"
)

// SessionResult is the validated outcome of a browser session cookie.
type SessionResult struct {
	Valid          bool
	SessionVersion int64
	SessionID      string // non-empty for v2 SQLite-tracked device sessions
	ExpiresAt      int64
}

// Authenticator encapsulates all instance-scoped authentication state
// (zero package-level globals).
type Authenticator struct {
	secret string

	mu             sync.RWMutex
	sessionTTL     int
	trustedProxies []*net.IPNet
	totpUsed       map[string]uint64 // secret -> highest accepted TOTP counter (anti-replay)
}

// New creates an instance-scoped Authenticator.
func New(secret string, sessionTTL int, trustedProxyCIDR string) *Authenticator {
	if sessionTTL <= 0 {
		sessionTTL = 86400
	}
	a := &Authenticator{
		secret:     secret,
		sessionTTL: sessionTTL,
		totpUsed:   make(map[string]uint64),
	}
	a.UpdateConfig(sessionTTL, trustedProxyCIDR)
	return a
}

// UpdateConfig hot-updates session TTL and comma-separated trusted proxy CIDRs.
func (a *Authenticator) UpdateConfig(sessionTTL int, trustedProxyCIDR string) {
	var parsed []*net.IPNet
	for _, part := range strings.Split(trustedProxyCIDR, ",") {
		cidr := strings.TrimSpace(part)
		if cidr == "" {
			continue
		}
		if _, ipnet, err := net.ParseCIDR(cidr); err == nil {
			parsed = append(parsed, ipnet)
		} else if ip := net.ParseIP(cidr); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			parsed = append(parsed, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}

	a.mu.Lock()
	if sessionTTL > 0 {
		a.sessionTTL = sessionTTL
	}
	a.trustedProxies = parsed
	a.mu.Unlock()
}

// SessionTTL returns the current configured session TTL in seconds.
func (a *Authenticator) SessionTTL() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessionTTL
}

// HashPassword hashes a plaintext password with bcrypt (cost 10).
func HashPassword(password string) (string, error) {
	pw := []byte(password)
	if len(pw) > bcryptMaxBytes {
		pw = pw[:bcryptMaxBytes]
	}
	h, err := bcrypt.GenerateFromPassword(pw, bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// VerifyPasswordTimingSafe compares password against hash, always executing
// bcrypt work even when expectedHash is empty to avoid timing side channels.
func VerifyPasswordTimingSafe(password, expectedHash string) bool {
	pw := []byte(password)
	if len(pw) > bcryptMaxBytes {
		pw = pw[:bcryptMaxBytes]
	}
	if expectedHash == "" {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), pw)
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(expectedHash), pw) == nil
}

// ---- signed cookie tokens ----

func (a *Authenticator) sign(payload string) string {
	mac := hmac.New(sha256.New, []byte(a.secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func encodeToken(payload, sig string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(payload + "|" + sig))
}

func decodeToken(token string) (string, error) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CreateSessionToken mints a signed session token bound to sessionVersion (legacy v1).
func (a *Authenticator) CreateSessionToken(sessionVersion int64) string {
	expiry := time.Now().Unix() + int64(a.SessionTTL())
	payload := fmt.Sprintf("sess|%d|%d", sessionVersion, expiry)
	return encodeToken(payload, a.sign(payload))
}

// CreateTrackedSessionToken mints a v2 signed session token bound to sessionVersion and device sessionID.
func (a *Authenticator) CreateTrackedSessionToken(sessionVersion int64, sessionID string) string {
	if sessionID == "" {
		return a.CreateSessionToken(sessionVersion)
	}
	expiry := time.Now().Unix() + int64(a.SessionTTL())
	payload := fmt.Sprintf("sess2|%d|%s|%d", sessionVersion, sessionID, expiry)
	return encodeToken(payload, a.sign(payload))
}

// SetSessionCookie builds a Set-Cookie header for an authenticated session (legacy v1).
func (a *Authenticator) SetSessionCookie(sessionVersion int64, secure bool) string {
	token := a.CreateSessionToken(sessionVersion)
	return buildCookie(SessionCookieName, token, a.SessionTTL(), secure)
}

// SetTrackedSessionCookie builds a Set-Cookie header for a v2 SQLite-tracked device session.
func (a *Authenticator) SetTrackedSessionCookie(sessionVersion int64, sessionID string, secure bool) string {
	token := a.CreateTrackedSessionToken(sessionVersion, sessionID)
	return buildCookie(SessionCookieName, token, a.SessionTTL(), secure)
}

// ValidateSession verifies the kw_session cookie (both v2 tracked and legacy v1)
// against the current sessionVersion.
func (a *Authenticator) ValidateSession(cookieHeader string, expectedVersion int64) SessionResult {
	if expectedVersion <= 0 {
		return SessionResult{}
	}
	rawTok := CookieValue(cookieHeader, SessionCookieName)
	if rawTok == "" {
		return SessionResult{}
	}
	decoded, err := decodeToken(rawTok)
	if err != nil {
		return SessionResult{}
	}
	parts := strings.Split(decoded, "|")
	switch {
	case len(parts) == 5 && parts[0] == "sess2":
		ver, err1 := strconv.ParseInt(parts[1], 10, 64)
		sid := parts[2]
		exp, err2 := strconv.ParseInt(parts[3], 10, 64)
		if err1 != nil || err2 != nil || ver != expectedVersion || sid == "" {
			return SessionResult{}
		}
		payload := fmt.Sprintf("sess2|%d|%s|%d", ver, sid, exp)
		if subtle.ConstantTimeCompare([]byte(parts[4]), []byte(a.sign(payload))) != 1 {
			return SessionResult{}
		}
		if time.Now().Unix() > exp {
			return SessionResult{}
		}
		return SessionResult{Valid: true, SessionVersion: ver, SessionID: sid, ExpiresAt: exp}
	case len(parts) == 4 && parts[0] == "sess":
		ver, err1 := strconv.ParseInt(parts[1], 10, 64)
		exp, err2 := strconv.ParseInt(parts[2], 10, 64)
		if err1 != nil || err2 != nil || ver != expectedVersion {
			return SessionResult{}
		}
		payload := fmt.Sprintf("sess|%d|%d", ver, exp)
		if subtle.ConstantTimeCompare([]byte(parts[3]), []byte(a.sign(payload))) != 1 {
			return SessionResult{}
		}
		if time.Now().Unix() > exp {
			return SessionResult{}
		}
		return SessionResult{Valid: true, SessionVersion: ver, ExpiresAt: exp}
	default:
		return SessionResult{}
	}
}

// ShouldRefreshSession reports whether a valid session is within the final 25% of its TTL.
func (a *Authenticator) ShouldRefreshSession(s SessionResult) bool {
	if !s.Valid || s.ExpiresAt <= 0 {
		return false
	}
	rem := s.ExpiresAt - time.Now().Unix()
	thresh := int64(a.SessionTTL()) / 4
	return rem > 0 && rem < thresh
}

// SetPendingCookie issues a short-lived purpose-scoped pending token (e.g. 2fa_verify vs 2fa_enroll).
func (a *Authenticator) SetPendingCookie(purpose string, sessionVersion int64, ttlSec int, secure bool) string {
	expiry := time.Now().Unix() + int64(ttlSec)
	payload := fmt.Sprintf("pend|%s|%d|%d", purpose, sessionVersion, expiry)
	return buildCookie(PendingCookieName, encodeToken(payload, a.sign(payload)), ttlSec, secure)
}

// ValidatePending verifies kw_pending matches the exact expected purpose and sessionVersion.
func (a *Authenticator) ValidatePending(cookieHeader, expectedPurpose string, expectedVersion int64) bool {
	rawTok := CookieValue(cookieHeader, PendingCookieName)
	if rawTok == "" {
		return false
	}
	decoded, err := decodeToken(rawTok)
	if err != nil {
		return false
	}
	parts := strings.Split(decoded, "|")
	if len(parts) != 5 || parts[0] != "pend" || parts[1] != expectedPurpose {
		return false
	}
	ver, err1 := strconv.ParseInt(parts[2], 10, 64)
	exp, err2 := strconv.ParseInt(parts[3], 10, 64)
	if err1 != nil || err2 != nil || ver != expectedVersion {
		return false
	}
	payload := fmt.Sprintf("pend|%s|%d|%d", parts[1], ver, exp)
	if subtle.ConstantTimeCompare([]byte(parts[4]), []byte(a.sign(payload))) != 1 {
		return false
	}
	return time.Now().Unix() <= exp
}

// SetSetupCookie signs a pending TOTP secret bound to purpose and sessionVersion.
func (a *Authenticator) SetSetupCookie(purpose, totpSecret string, sessionVersion int64, ttlSec int, secure bool) string {
	expiry := time.Now().Unix() + int64(ttlSec)
	payload := fmt.Sprintf("setup|%s|%d|%s|%d", purpose, sessionVersion, totpSecret, expiry)
	return buildCookie(SetupCookieName, encodeToken(payload, a.sign(payload)), ttlSec, secure)
}

// ValidateSetup verifies kw_setup and returns the pending TOTP secret only if purpose
// and sessionVersion match.
func (a *Authenticator) ValidateSetup(cookieHeader, expectedPurpose string, expectedVersion int64) (string, bool) {
	rawTok := CookieValue(cookieHeader, SetupCookieName)
	if rawTok == "" {
		return "", false
	}
	decoded, err := decodeToken(rawTok)
	if err != nil {
		return "", false
	}
	parts := strings.Split(decoded, "|")
	if len(parts) != 6 || parts[0] != "setup" || parts[1] != expectedPurpose {
		return "", false
	}
	ver, err1 := strconv.ParseInt(parts[2], 10, 64)
	exp, err2 := strconv.ParseInt(parts[4], 10, 64)
	if err1 != nil || err2 != nil || ver != expectedVersion || parts[3] == "" {
		return "", false
	}
	payload := fmt.Sprintf("setup|%s|%d|%s|%d", parts[1], ver, parts[3], exp)
	if subtle.ConstantTimeCompare([]byte(parts[5]), []byte(a.sign(payload))) != 1 {
		return "", false
	}
	if time.Now().Unix() > exp {
		return "", false
	}
	return parts[3], true
}
