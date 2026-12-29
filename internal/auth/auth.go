package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	SessionCookieName     = "kw_session"
	PendingCookieName     = "kw_pending"
	SetupCookieName       = "kw_setup"
	ShareUnlockCookieName = "kw_su"
	ShareVisitCookieName  = "kw_sv"
	RouteCookieName       = "kw_route"
	RouteCookiePrefix     = "kw_route_"

	Purpose2FAVerify  = "2fa_verify"
	Purpose2FAEnroll  = "2fa_enroll"
	PurposeFirstSetup = "first_setup"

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

	mu           sync.RWMutex
	sessionTTL   int
	trustedProxy *net.IPNet
	totpUsed     map[string]uint64 // secret -> highest accepted TOTP counter (anti-replay)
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

// UpdateConfig hot-updates session TTL and trusted proxy CIDR.
func (a *Authenticator) UpdateConfig(sessionTTL int, trustedProxyCIDR string) {
	var parsed *net.IPNet
	cidr := strings.TrimSpace(trustedProxyCIDR)
	if cidr != "" {
		if _, ipnet, err := net.ParseCIDR(cidr); err == nil {
			parsed = ipnet
		} else if ip := net.ParseIP(cidr); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			parsed = &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
		}
	}

	a.mu.Lock()
	if sessionTTL > 0 {
		a.sessionTTL = sessionTTL
	}
	a.trustedProxy = parsed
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

// SetShareUnlockCookie mints a path-scoped HttpOnly cookie proving the visitor
// unlocked a passcode-protected share at /s/<key>/. Strictly scoped to cookiePath
// (e.g. "/s/<key>/") so multiple open share tabs never collide or leak across paths.
func (a *Authenticator) SetShareUnlockCookie(shareID, keyHash, cookiePath string, expiresAt *time.Time, secure bool) string {
	ttl := 24 * 3600
	if expiresAt != nil {
		if rem := int(time.Until(*expiresAt).Seconds()); rem < ttl {
			ttl = rem
		}
	}
	if ttl < 60 {
		ttl = 60
	}
	exp := time.Now().Unix() + int64(ttl)
	kh := keyHash
	if len(kh) > 16 {
		kh = kh[:16]
	}
	payload := fmt.Sprintf("su|%s|%s|%d", shareID, kh, exp)
	return buildScopedCookie(ShareUnlockCookieName, encodeToken(payload, a.sign(payload)), cookiePath, ttl, secure)
}

// ValidateShareUnlockCookie cryptographically verifies kw_su against shareID and keyHash.
func (a *Authenticator) ValidateShareUnlockCookie(cookieHeader, shareID, keyHash string) bool {
	if shareID == "" || keyHash == "" {
		return false
	}
	rawTok := CookieValue(cookieHeader, ShareUnlockCookieName)
	if rawTok == "" {
		return false
	}
	decoded, err := decodeToken(rawTok)
	if err != nil {
		return false
	}
	parts := strings.Split(decoded, "|")
	if len(parts) != 5 || parts[0] != "su" || parts[1] != shareID {
		return false
	}
	kh := keyHash
	if len(kh) > 16 {
		kh = kh[:16]
	}
	if subtle.ConstantTimeCompare([]byte(parts[2]), []byte(kh)) != 1 {
		return false
	}
	exp, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	payload := fmt.Sprintf("su|%s|%s|%d", parts[1], parts[2], exp)
	return subtle.ConstantTimeCompare([]byte(parts[4]), []byte(a.sign(payload))) == 1
}

// SetShareVisitCookie mints a path-scoped HttpOnly cookie marking that this browser
// already consumed one visit slot on /s/<key>/ (prevents sub-assets from double-counting max_uses).
func (a *Authenticator) SetShareVisitCookie(shareID, cookiePath string, expiresAt *time.Time, secure bool) string {
	ttl := 24 * 3600
	if expiresAt != nil {
		if rem := int(time.Until(*expiresAt).Seconds()); rem < ttl {
			ttl = rem
		}
	}
	if ttl < 60 {
		ttl = 60
	}
	exp := time.Now().Unix() + int64(ttl)
	payload := fmt.Sprintf("sv|%s|%d", shareID, exp)
	return buildScopedCookie(ShareVisitCookieName, encodeToken(payload, a.sign(payload)), cookiePath, ttl, secure)
}

// ValidateShareVisitCookie cryptographically verifies kw_sv against shareID.
func (a *Authenticator) ValidateShareVisitCookie(cookieHeader, shareID string) bool {
	if shareID == "" {
		return false
	}
	rawTok := CookieValue(cookieHeader, ShareVisitCookieName)
	if rawTok == "" {
		return false
	}
	decoded, err := decodeToken(rawTok)
	if err != nil {
		return false
	}
	parts := strings.Split(decoded, "|")
	if len(parts) != 4 || parts[0] != "sv" || parts[1] != shareID {
		return false
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	payload := fmt.Sprintf("sv|%s|%d", parts[1], exp)
	return subtle.ConstantTimeCompare([]byte(parts[3]), []byte(a.sign(payload))) == 1
}

// ParseDeviceLabel extracts a concise human-readable OS + browser label from User-Agent.
func ParseDeviceLabel(ua string) string {
	u := strings.ToLower(strings.TrimSpace(ua))
	if u == "" {
		return "未知设备"
	}
	osName := "桌面设备"
	switch {
	case strings.Contains(u, "iphone"):
		osName = "iPhone"
	case strings.Contains(u, "ipad"):
		osName = "iPad"
	case strings.Contains(u, "android"):
		osName = "Android"
	case strings.Contains(u, "mac os x") || strings.Contains(u, "macintosh"):
		osName = "macOS"
	case strings.Contains(u, "windows"):
		osName = "Windows"
	case strings.Contains(u, "linux"):
		osName = "Linux"
	}
	browser := "浏览器"
	switch {
	case strings.Contains(u, "edg/"):
		browser = "Edge"
	case strings.Contains(u, "firefox/"):
		browser = "Firefox"
	case strings.Contains(u, "chrome/") || strings.Contains(u, "crios/"):
		browser = "Chrome"
	case strings.Contains(u, "safari/"):
		browser = "Safari"
	case strings.Contains(u, "curl/"):
		return "curl 客户端"
	}
	return osName + " · " + browser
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

// ClearCookie returns a Set-Cookie header that expires a gateway cookie.
func ClearCookie(name string, secure bool) string {
	s := fmt.Sprintf("%s=; HttpOnly; Path=/; SameSite=Lax; Max-Age=0; Expires=Thu, 01 Jan 1970 00:00:00 GMT", name)
	if secure {
		s += "; Secure"
	}
	return s
}

func buildCookie(name, value string, maxAgeSec int, secure bool) string {
	return buildScopedCookie(name, value, "/", maxAgeSec, secure)
}

func buildScopedCookie(name, value, cookiePath string, maxAgeSec int, secure bool) string {
	if cookiePath == "" {
		cookiePath = "/"
	}
	expires := time.Now().Add(time.Duration(maxAgeSec) * time.Second).UTC().Format(http.TimeFormat)
	s := fmt.Sprintf("%s=%s; HttpOnly; Path=%s; SameSite=Lax; Max-Age=%d; Expires=%s",
		name, value, cookiePath, maxAgeSec, expires)
	if secure {
		s += "; Secure"
	}
	return s
}

// ---- route cookies (bare-path fallback for single-domain path-prefixed SPAs) ----

// SetRouteCookies returns Set-Cookie headers for both service-specific and recent route cookies.
func SetRouteCookies(prefix string, secure bool) []string {
	specific := RouteCookieNameForPrefix(prefix)
	secAttr := ""
	if secure {
		secAttr = "; Secure"
	}
	return []string{
		fmt.Sprintf("%s=%s; HttpOnly; Path=/; SameSite=Lax%s", specific, prefix, secAttr),
		fmt.Sprintf("%s=%s; HttpOnly; Path=/; SameSite=Lax%s", RouteCookieName, prefix, secAttr),
	}
}

// ClearRouteCookies returns Set-Cookie headers clearing all route cookies in cookieHeader.
func ClearRouteCookies(cookieHeader string, secure bool) []string {
	var out []string
	for name := range ParseCookies(cookieHeader) {
		if name == RouteCookieName || strings.HasPrefix(name, RouteCookiePrefix) {
			out = append(out, ClearCookie(name, secure))
		}
	}
	return out
}

// RouteCookieNameForPrefix builds a short stable cookie name for a service prefix.
func RouteCookieNameForPrefix(prefix string) string {
	if prefix == "" {
		return RouteCookieName
	}
	h := sha256.Sum256([]byte(prefix))
	return RouteCookiePrefix + hex.EncodeToString(h[:4])
}

// GetRouteCookieForRequest picks the best route prefix for an unclaimed bare request.
func GetRouteCookieForRequest(cookieHeader, requestPath, referer string) string {
	if requestPath == "/" {
		return ""
	}
	cookies := ParseCookies(cookieHeader)
	seen := make(map[string]bool)
	routes := make([]string, 0, len(cookies))
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		routes = append(routes, v)
	}
	add(cookies[RouteCookieName])
	for k, v := range cookies {
		if strings.HasPrefix(k, RouteCookiePrefix) {
			add(v)
		}
	}
	if len(routes) == 0 {
		return ""
	}
	if r := bestRouteMatch(routes, requestPath); r != "" {
		return r
	}
	if referer != "" {
		if u, err := url.Parse(referer); err == nil && u.Path != "" {
			if r := bestRouteMatch(routes, u.Path); r != "" {
				return r
			}
		}
	}
	if len(routes) == 1 {
		return routes[0]
	}
	return cookies[RouteCookieName]
}

func bestRouteMatch(routes []string, p string) string {
	if p == "" {
		return ""
	}
	best := ""
	for _, r := range routes {
		pref := strings.TrimRight(r, "/")
		if p == pref || strings.HasPrefix(p, pref+"/") {
			if len(r) > len(best) {
				best = r
			}
		}
	}
	return best
}

// StripGatewayCookies removes every gateway cookie (including 2FA pending/setup cookies)
// before forwarding Cookie headers to upstream backends.
func StripGatewayCookies(cookieHeader string) string {
	if cookieHeader == "" {
		return ""
	}
	parts := strings.Split(cookieHeader, ";")
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name := part
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			name = strings.TrimSpace(part[:idx])
		}
		if name == SessionCookieName ||
			name == PendingCookieName ||
			name == SetupCookieName ||
			name == ShareUnlockCookieName ||
			name == ShareVisitCookieName ||
			name == "kw_share" ||
			name == RouteCookieName ||
			strings.HasPrefix(name, RouteCookiePrefix) {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, "; ")
}

// CookieValue extracts a single cookie value without allocating a map.
func CookieValue(cookieHeader, name string) string {
	for len(cookieHeader) > 0 {
		for len(cookieHeader) > 0 && (cookieHeader[0] == ';' || cookieHeader[0] == ' ' || cookieHeader[0] == '\t') {
			cookieHeader = cookieHeader[1:]
		}
		if cookieHeader == "" {
			return ""
		}
		end := strings.IndexByte(cookieHeader, ';')
		var pair string
		if end < 0 {
			pair, cookieHeader = cookieHeader, ""
		} else {
			pair, cookieHeader = cookieHeader[:end], cookieHeader[end+1:]
		}
		eq := strings.IndexByte(pair, '=')
		if eq < 0 {
			continue
		}
		if strings.TrimSpace(pair[:eq]) == name {
			return strings.TrimSpace(pair[eq+1:])
		}
	}
	return ""
}

// ParseCookies parses a Cookie header into a map.
func ParseCookies(cookieHeader string) map[string]string {
	out := make(map[string]string)
	if cookieHeader == "" {
		return out
	}
	for _, pair := range strings.Split(cookieHeader, ";") {
		pair = strings.TrimSpace(pair)
		idx := strings.IndexByte(pair, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(pair[:idx])
		v := strings.TrimSpace(pair[idx+1:])
		if k != "" {
			out[k] = v
		}
	}
	return out
}

// ---- trusted proxy / client IP / scheme / CSRF ----

// FromTrustedProxy reports whether r arrived from the configured trusted reverse proxy CIDR.
func (a *Authenticator) FromTrustedProxy(r *http.Request) bool {
	return a.fromTrustedProxy(r)
}

func (a *Authenticator) fromTrustedProxy(r *http.Request) bool {
	a.mu.RLock()
	tp := a.trustedProxy
	a.mu.RUnlock()
	if tp == nil {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && tp.Contains(ip)
}

// ClientIP returns the verified client IP, honoring X-Forwarded-For / X-Real-IP
// only when the TCP peer is inside the configured trusted proxy CIDR.
// Walks X-Forwarded-For right-to-left skipping trusted proxy hops so a client
// cannot spoof leftmost entries to bypass rate limits or suppress login alerts.
func (a *Authenticator) ClientIP(r *http.Request) string {
	a.mu.RLock()
	tp := a.trustedProxy
	a.mu.RUnlock()

	if tp != nil && a.fromTrustedProxy(r) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			var fallback string
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				ip := net.ParseIP(cand)
				if ip == nil {
					continue
				}
				if fallback == "" {
					fallback = ip.String()
				}
				if !tp.Contains(ip) {
					return ip.String()
				}
			}
			if fallback != "" {
				return fallback
			}
		}
		if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
			if ip := net.ParseIP(xri); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// IsSecureRequest reports whether the request arrived via HTTPS (either directly
// or via a trusted reverse proxy reporting X-Forwarded-Proto: https).
func (a *Authenticator) IsSecureRequest(r *http.Request, publicOrigin string) bool {
	if r.TLS != nil {
		return true
	}
	if strings.HasPrefix(strings.ToLower(publicOrigin), "https://") {
		return true
	}
	if !a.fromTrustedProxy(r) {
		return false
	}
	return strings.HasPrefix(strings.ToLower(r.Header.Get("X-Forwarded-Proto")), "https")
}

// SameOriginRequest enforces CSRF protection for state-changing browser requests.
func SameOriginRequest(r *http.Request) bool {
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs == "cross-site" {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Non-browser clients (curl/scripts) omit Origin.
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}
