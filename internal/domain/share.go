package domain

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var shareSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// ValidateShareSlug validates an optional custom share key mounted at /s/<slug>/.
func ValidateShareSlug(raw string) (string, error) {
	s := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "/"))
	if s == "" {
		return "", nil
	}
	if strings.HasPrefix(s, "kws_") {
		return "", fmt.Errorf("%w: custom share slug cannot start with reserved prefix 'kws_'", ErrInvalidInput)
	}
	if s == "." || s == ".." || strings.Contains(s, "/") || !shareSlugRe.MatchString(s) {
		return "", fmt.Errorf("%w: invalid share slug %q (use 1-64 lowercase letters, digits, '-', '_', '.')", ErrInvalidInput, raw)
	}
	return s, nil
}

// ValidateShareNetwork validates and normalizes a ShareNetwork value (defaults to public).
func ValidateShareNetwork(raw ShareNetwork) (ShareNetwork, error) {
	v := ShareNetwork(strings.TrimSpace(strings.ToLower(string(raw))))
	switch v {
	case "", ShareNetworkPublic:
		return ShareNetworkPublic, nil
	case ShareNetworkLAN:
		return ShareNetworkLAN, nil
	default:
		return "", fmt.Errorf("%w: invalid share network %q (use public or lan)", ErrInvalidInput, raw)
	}
}

// ValidateShareCapability validates and normalizes a ShareCapability value (defaults to readonly).
func ValidateShareCapability(raw ShareCapability) (ShareCapability, error) {
	v := ShareCapability(strings.TrimSpace(strings.ToLower(string(raw))))
	switch v {
	case "", ShareCapReadOnly:
		return ShareCapReadOnly, nil
	case ShareCapInteractive, ShareCapRealtime:
		return v, nil
	default:
		return "", fmt.Errorf("%w: invalid share capability %q (use readonly, interactive, or realtime)", ErrInvalidInput, raw)
	}
}

// ValidateSharePasscode checks optional passcode constraints (4..64 runes and <= 72 UTF-8 bytes for bcrypt).
func ValidateSharePasscode(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	n := len([]rune(p))
	if n < 4 || n > 64 || len(p) > 72 {
		return "", fmt.Errorf("%w: passcode must be 4-64 characters (max 72 bytes)", ErrInvalidInput)
	}
	if strings.ContainsAny(p, "\r\n\x00") {
		return "", fmt.Errorf("%w: passcode contains invalid control characters", ErrInvalidInput)
	}
	return p, nil
}

// ValidateShareUpstreamURL validates a direct upstream URL for a standalone Share proxy.
// Enforces loopback/private/CGNAT SSRF boundary and optional self-loop guard while preserving
// exact path, trailing slash, and optional query string.
func ValidateShareUpstreamURL(raw string, selfCheck HostCheckFunc) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("%w: upstream URL is required", ErrInvalidInput)
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return "", fmt.Errorf("%w: upstream URL contains invalid characters", ErrInvalidInput)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("%w: invalid upstream URL: %v", ErrInvalidInput, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("%w: upstream URL scheme must be http or https", ErrInvalidInput)
	}
	if u.User != nil {
		return "", fmt.Errorf("%w: upstream URL cannot embed userinfo credentials", ErrInvalidInput)
	}
	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("%w: upstream URL missing host", ErrInvalidInput)
	}
	if err := ValidateHost(host); err != nil {
		return "", err
	}
	port := 80
	if scheme == "https" {
		port = 443
	}
	if ps := u.Port(); ps != "" {
		var p int
		if _, serr := fmt.Sscanf(ps, "%d", &p); serr != nil || p < 1 || p > 65535 {
			return "", fmt.Errorf("%w: invalid port %q in upstream URL", ErrInvalidInput, ps)
		}
		port = p
	}
	if selfCheck != nil {
		if err := selfCheck(host, port); err != nil {
			return "", err
		}
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: upstream URL path must not contain '..'", ErrInvalidInput)
		}
	}
	u.Scheme = scheme
	u.Fragment = ""
	return u.String(), nil
}
