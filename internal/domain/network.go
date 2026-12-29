package domain

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	MaxNameLen        = 200
	MaxDescriptionLen = 500
	MaxCategoryLen    = 100
	MaxTokenNameLen   = 100
	MinPasswordLen    = 8
	DefaultHost       = "0.0.0.0"
	DefaultPort       = 1314
	DefaultSessionTTL = 86400
	DefaultSiteTitle  = "Keyway"
	SystemPrefix      = "/_"
	ProxyPrefix       = "/p"
	SharePrefix       = "/s"
)

var (
	usernameRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]{0,31}$`)
	cgnatNet   = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}
)

// HostCheckFunc allows injecting an optional self-loop check (bound to the running gateway port).
type HostCheckFunc func(host string, port int) error

// IsValidUsername validates the single owner display/SSO username.
func IsValidUsername(name string) bool {
	return usernameRe.MatchString(name)
}

// IsValidHeaderName checks RFC 7230 HTTP header token syntax.
func IsValidHeaderName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		if strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0 {
			continue
		}
		return false
	}
	return true
}

// ValidatePublicOrigin validates an optional single-domain public origin
// such as "https://gw.example.com" (no path, query, fragment, or userinfo).
func ValidatePublicOrigin(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	raw = strings.TrimRight(raw, "/")
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: invalid public_origin: %v", ErrInvalidInput, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%w: public_origin scheme must be http or https", ErrInvalidInput)
	}
	if u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%w: public_origin must be scheme://host[:port] with no path", ErrInvalidInput)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// ValidateTrustedProxy validates a CIDR or single IP (empty disables trust).
func ValidateTrustedProxy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if _, _, err := net.ParseCIDR(raw); err == nil {
		return raw, nil
	}
	if ip := net.ParseIP(raw); ip != nil {
		if ip.To4() != nil {
			return ip.String() + "/32", nil
		}
		return ip.String() + "/128", nil
	}
	return "", fmt.Errorf("%w: trusted_proxy must be a valid IP or CIDR", ErrInvalidInput)
}

// IsTrustedProxyTooBroad reports whether cidr covers 0.0.0.0/0 or ::/0.
func IsTrustedProxyTooBroad(cidr string) bool {
	_, ipnet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return false
	}
	ones, bits := ipnet.Mask.Size()
	return bits != 0 && ones == 0
}

// IsPrivateIP reports whether ip is loopback, RFC 1918, RFC 6598 (CGNAT/Tailscale),
// or IPv6 ULA — explicitly rejecting link-local / cloud metadata ranges.
func IsPrivateIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || cgnatNet.Contains(ip)
}

// ResolveAllowedIPs resolves host and verifies EVERY resolved IP is private/loopback.
func ResolveAllowedIPs(ctx context.Context, host string) ([]net.IP, error) {
	lower := strings.ToLower(strings.TrimSpace(host))
	if lower == "" {
		return nil, fmt.Errorf("%w: empty host", ErrDisallowedHost)
	}
	// Strip optional brackets around IPv6 literal.
	if strings.HasPrefix(lower, "[") && strings.HasSuffix(lower, "]") {
		lower = lower[1 : len(lower)-1]
	}

	if ip := net.ParseIP(lower); ip != nil {
		if !IsPrivateIP(ip) {
			return nil, fmt.Errorf("%w: %s", ErrDisallowedHost, lower)
		}
		return []net.IP{ip}, nil
	}

	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") {
		return []net.IP{net.IPv4(127, 0, 0, 1), net.ParseIP("::1")}, nil
	}

	lookupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(lookupCtx, lower)
	if err != nil || len(addrs) == 0 {
		return nil, fmt.Errorf("%w: cannot resolve %s", ErrDisallowedHost, lower)
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if !IsPrivateIP(a.IP) {
			return nil, fmt.Errorf("%w: %s resolved to non-private address %s", ErrDisallowedHost, lower, a.IP)
		}
		ips = append(ips, a.IP)
	}
	return ips, nil
}

// ValidateHost checks whether host is allowed as a backend target.
func ValidateHost(host string) error {
	_, err := ResolveAllowedIPs(context.Background(), host)
	return err
}
