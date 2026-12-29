package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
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
)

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
