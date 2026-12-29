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
	MaxNameLen         = 200
	MaxDescriptionLen  = 500
	MaxCategoryLen     = 100
	MaxTokenNameLen    = 100
	MaxSiteTitleLen    = 80
	MinPasswordLen     = 8
	MaxPasswordBytes   = 72
	MaxTokenExpireDays = 3650
	DefaultHost        = "0.0.0.0"
	DefaultPort        = 1314
	MinSessionTTL      = 300
	DefaultSessionTTL  = 86400
	MaxSessionTTL      = 30 * 86400
	DefaultSiteTitle   = "Keyway"
	SystemPrefix       = "/_"
	ProxyPrefix        = "/p"
	SharePrefix        = "/s"
	TokenPrefix        = "kw_"
	ShareKeyPrefix     = "kws_"
	ShareIDPrefix      = "sh_"
	PushIDPrefix       = "push_"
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

// ValidatePassword enforces consistent password length constraints (min 8 chars, max 72 UTF-8 bytes for bcrypt).
func ValidatePassword(pw string) error {
	if len([]rune(pw)) < MinPasswordLen {
		return fmt.Errorf("%w: password must be at least %d characters", ErrInvalidInput, MinPasswordLen)
	}
	if len(pw) > MaxPasswordBytes {
		return fmt.Errorf("%w: password must not exceed %d bytes", ErrInvalidInput, MaxPasswordBytes)
	}
	return nil
}

// ValidateTokenExpireDays enforces consistent token lifetime bounds (0 = never, or 1..MaxTokenExpireDays).
func ValidateTokenExpireDays(days int) error {
	if days < 0 || days > MaxTokenExpireDays {
		return fmt.Errorf("%w: expire_days must be between 0 and %d", ErrInvalidInput, MaxTokenExpireDays)
	}
	return nil
}

// ValidateHostSyntax performs pure, zero-I/O syntax and literal-IP checks for a backend host.
// It rejects empty hosts, control/whitespace characters, and non-private IP literals without
// triggering blocking DNS lookups inside write transactions. Network DNS resolution + SSRF
// verification must still run off-lock via ValidateHost / ResolveAllowedIPs and at dial time.
func ValidateHostSyntax(host string) error {
	lower := strings.ToLower(strings.TrimSpace(host))
	if lower == "" {
		return fmt.Errorf("%w: empty host", ErrDisallowedHost)
	}
	if strings.ContainsAny(lower, " \t\r\n/\\?#@:") {
		// Allow bracketed or bare IPv6 literals containing ':'
		raw := lower
		if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
			raw = raw[1 : len(raw)-1]
		}
		if ip := net.ParseIP(raw); ip != nil {
			if !IsPrivateIP(ip) {
				return fmt.Errorf("%w: %s", ErrDisallowedHost, raw)
			}
			return nil
		}
		return fmt.Errorf("%w: invalid host %q", ErrDisallowedHost, host)
	}
	if ip := net.ParseIP(lower); ip != nil {
		if !IsPrivateIP(ip) {
			return fmt.Errorf("%w: %s", ErrDisallowedHost, lower)
		}
		return nil
	}
	return nil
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

// ValidateTrustedProxy validates one or more comma-separated IPs or CIDRs (empty disables trust).
// Normalizes bare IPs to /32 or /128 and deduplicates entries (e.g. "127.0.0.1/32,::1/128").
func ValidateTrustedProxy(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		var norm string
		if _, _, err := net.ParseCIDR(item); err == nil {
			norm = item
		} else if ip := net.ParseIP(item); ip != nil {
			if ip.To4() != nil {
				norm = ip.String() + "/32"
			} else {
				norm = ip.String() + "/128"
			}
		} else {
			return "", fmt.Errorf("%w: trusted_proxy entry %q must be a valid IP or CIDR", ErrInvalidInput, item)
		}
		if !seen[norm] {
			seen[norm] = true
			out = append(out, norm)
		}
	}
	return strings.Join(out, ","), nil
}

// IsTrustedProxyTooBroad reports whether any CIDR in a comma-separated list covers 0.0.0.0/0 or ::/0.
func IsTrustedProxyTooBroad(raw string) bool {
	for _, part := range strings.Split(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		_, ipnet, err := net.ParseCIDR(item)
		if err != nil {
			continue
		}
		ones, bits := ipnet.Mask.Size()
		if bits != 0 && ones == 0 {
			return true
		}
	}
	return false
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
