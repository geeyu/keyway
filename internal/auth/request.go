package auth

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// FromTrustedProxy reports whether r arrived from any configured trusted reverse proxy CIDR.
func (a *Authenticator) FromTrustedProxy(r *http.Request) bool {
	return a.fromTrustedProxy(r)
}

func containsTrustedIP(nets []*net.IPNet, ip net.IP) bool {
	if ip == nil {
		return false
	}
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (a *Authenticator) fromTrustedProxy(r *http.Request) bool {
	a.mu.RLock()
	tps := a.trustedProxies
	a.mu.RUnlock()
	if len(tps) == 0 {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return containsTrustedIP(tps, net.ParseIP(host))
}

// ClientIP returns the verified client IP, honoring X-Forwarded-For / X-Real-IP
// only when the TCP peer is inside a configured trusted proxy CIDR.
// Walks X-Forwarded-For right-to-left skipping trusted proxy hops so a client
// cannot spoof leftmost entries to bypass rate limits or suppress login alerts.
func (a *Authenticator) ClientIP(r *http.Request) string {
	a.mu.RLock()
	tps := a.trustedProxies
	a.mu.RUnlock()

	if len(tps) > 0 && a.fromTrustedProxy(r) {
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
				if !containsTrustedIP(tps, ip) {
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
