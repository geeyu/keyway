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
	usernameRe    = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_-]{0,31}$`)
	pathSegmentRe = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
	shareSlugRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	slugStripRe   = regexp.MustCompile(`[^a-z0-9_-]`)
	slugDashRe    = regexp.MustCompile(`-+`)
	iconRe        = regexp.MustCompile(`^(?:|none|preset:[a-z0-9-]{1,32})$`)
	cgnatNet      = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}
)

var reservedGatewayPrefixes = []string{
	"/_",
	"/p",
	"/s",
	"/.well-known",
	"/favicon.ico",
	"/apple-touch-icon.png",
	"/apple-touch-icon-precomposed.png",
	"/manifest.webmanifest",
	"/sw.js",
}

// ValidateServiceIcon checks that icon is "", "none", or "preset:<slug>".
func ValidateServiceIcon(raw string) (string, error) {
	v := strings.TrimSpace(strings.ToLower(raw))
	if !iconRe.MatchString(v) {
		return "", fmt.Errorf("%w: invalid icon %q", ErrInvalidInput, raw)
	}
	return v, nil
}

// ValidateAccessMode validates and normalizes an AccessMode string.
func ValidateAccessMode(raw AccessMode) (AccessMode, error) {
	v := AccessMode(strings.TrimSpace(strings.ToLower(string(raw))))
	switch v {
	case "", AccessPrivate:
		return AccessPrivate, nil
	case AccessLAN, AccessLANOnly, AccessPublic:
		return v, nil
	default:
		return "", fmt.Errorf("%w: invalid access_mode %q (use private, lan, lan_only, or public)", ErrInvalidInput, raw)
	}
}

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

// SlugifyName derives a URL-safe slug from a human display name.
func SlugifyName(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	slug = strings.ReplaceAll(slug, " ", "-")
	slug = slugStripRe.ReplaceAllString(slug, "")
	slug = slugDashRe.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return "service"
	}
	if len(slug) > 48 {
		slug = strings.TrimRight(slug[:48], "-")
		if slug == "" {
			return "service"
		}
	}
	return slug
}

// NormalizePath ensures a leading slash and strips trailing slashes (except "/").
func NormalizePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "/"
	}
	return p
}

// ValidateServicePath checks a normalized service path (must be non-root, safe segments, no traversal).
func ValidateServicePath(p string) error {
	if p == "" || p == "/" {
		return fmt.Errorf("%w: path must be a non-root path such as /app", ErrInvalidInput)
	}
	if !strings.HasPrefix(p, "/") {
		return fmt.Errorf("%w: path must start with /", ErrInvalidInput)
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "" {
			return fmt.Errorf("%w: path cannot contain empty segments", ErrInvalidInput)
		}
		if seg == "." || seg == ".." {
			return fmt.Errorf("%w: path cannot contain %q", ErrInvalidInput, seg)
		}
		if !pathSegmentRe.MatchString(seg) {
			return fmt.Errorf("%w: path segment %q contains invalid characters", ErrInvalidInput, seg)
		}
	}
	return nil
}

// IsReservedGatewayPath reports whether p collides with a gateway-owned path.
func IsReservedGatewayPath(p string) bool {
	if p == "/" {
		return true
	}
	for _, r := range reservedGatewayPrefixes {
		if p == r || strings.HasPrefix(p, r+"/") {
			return true
		}
	}
	return false
}

// ValidateRootPaths normalizes and validates root_paths entries.
func ValidateRootPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
			return nil, fmt.Errorf("%w: root path %q must start with a single /", ErrInvalidInput, raw)
		}
		p = strings.TrimRight(p, "/")
		if p == "" {
			return nil, fmt.Errorf("%w: root path cannot be /", ErrInvalidInput)
		}
		for _, seg := range strings.Split(p[1:], "/") {
			if seg == "" {
				return nil, fmt.Errorf("%w: root path %q contains empty segment", ErrInvalidInput, raw)
			}
			if seg == "." || seg == ".." {
				return nil, fmt.Errorf("%w: root path %q cannot contain %q", ErrInvalidInput, raw, seg)
			}
			if !pathSegmentRe.MatchString(seg) {
				return nil, fmt.Errorf("%w: root path %q segment %q has invalid characters", ErrInvalidInput, raw, seg)
			}
		}
		if IsReservedGatewayPath(p) {
			return nil, fmt.Errorf("%w: root path %s is reserved by gateway", ErrInvalidInput, p)
		}
		if seen[p] {
			return nil, fmt.Errorf("%w: duplicate root path %s", ErrInvalidInput, p)
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, nil
}

// ValidateBackendPath validates an optional backend_path (no scheme/CRLF/traversal).
func ValidateBackendPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "\r\n?#") {
		return "", fmt.Errorf("%w: backend_path cannot contain query, fragment, or control chars", ErrInvalidInput)
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if strings.HasPrefix(p, "//") {
		return "", fmt.Errorf("%w: backend_path cannot start with //", ErrInvalidInput)
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: backend_path cannot contain ..", ErrInvalidInput)
		}
	}
	return p, nil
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

// HostCheckFunc allows injecting an optional self-loop check (bound to the running gateway port).
type HostCheckFunc func(host string, port int) error

// PrepareNewService validates all fields, allocates unique ID/path/sort_order, and
// checks global uniqueness against existing services (path + root_paths).
func PrepareNewService(existing []Service, svc Service, selfCheck HostCheckFunc) (Service, error) {
	svc.Name = strings.TrimSpace(svc.Name)
	if svc.Name == "" {
		return svc, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if len([]rune(svc.Name)) > MaxNameLen {
		return svc, fmt.Errorf("%w: name exceeds %d characters", ErrInvalidInput, MaxNameLen)
	}
	svc.Description = strings.TrimSpace(svc.Description)
	if len([]rune(svc.Description)) > MaxDescriptionLen {
		return svc, fmt.Errorf("%w: description exceeds %d characters", ErrInvalidInput, MaxDescriptionLen)
	}
	svc.Category = strings.TrimSpace(svc.Category)
	if len([]rune(svc.Category)) > MaxCategoryLen {
		return svc, fmt.Errorf("%w: category exceeds %d characters", ErrInvalidInput, MaxCategoryLen)
	}

	svc.Scheme = strings.ToLower(strings.TrimSpace(svc.Scheme))
	if svc.Scheme == "" {
		svc.Scheme = "http"
	}
	if svc.Scheme != "http" && svc.Scheme != "https" && svc.Scheme != SchemeStatic {
		return svc, fmt.Errorf("%w: scheme must be http, https, or static", ErrInvalidInput)
	}

	if svc.Scheme == SchemeStatic {
		bp, err := ValidateStaticBackendPath(svc.BackendPath)
		if err != nil {
			return svc, err
		}
		svc.BackendPath = bp
		svc.Host = "local"
		svc.Port = 0
		svc.WebSocket = false
		svc.PreserveHost = false
		svc.InsecureSkipVerify = false
		svc.HealthPath = ""
	} else {
		svc.Host = strings.TrimSpace(svc.Host)
		if svc.Host == "" {
			svc.Host = "127.0.0.1"
		}
		if err := ValidateHost(svc.Host); err != nil {
			return svc, err
		}
		if svc.Port < 1 || svc.Port > 65535 {
			return svc, fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidInput)
		}
		if selfCheck != nil {
			if err := selfCheck(svc.Host, svc.Port); err != nil {
				return svc, err
			}
		}
		bp, err := ValidateBackendPath(svc.BackendPath)
		if err != nil {
			return svc, err
		}
		svc.BackendPath = bp

		hp, err := ValidateBackendPath(svc.HealthPath)
		if err != nil {
			return svc, fmt.Errorf("%w: invalid health_path", ErrInvalidInput)
		}
		svc.HealthPath = hp
	}
	if svc.BWLimit < 0 {
		return svc, fmt.Errorf("%w: bw_limit must be >= 0", ErrInvalidInput)
	}

	ic, err := ValidateServiceIcon(svc.Icon)
	if err != nil {
		return svc, err
	}
	svc.Icon = ic

	if svc.AccessMode == "" && svc.NoAuth {
		svc.AccessMode = AccessPublic
	}
	am, err := ValidateAccessMode(svc.AccessMode)
	if err != nil {
		return svc, err
	}
	svc.AccessMode = am
	svc.NoAuth = am == AccessPublic

	rps, err := ValidateRootPaths(svc.RootPaths)
	if err != nil {
		return svc, err
	}
	if err := checkRootPathsUnique(existing, "", rps); err != nil {
		return svc, err
	}
	svc.RootPaths = rps

	// Allocate unique ID.
	baseID := strings.TrimSpace(svc.ID)
	if baseID == "" {
		baseID = SlugifyName(svc.Name)
	} else {
		baseID = SlugifyName(baseID)
	}
	svc.ID = baseID
	for n := 2; hasServiceID(existing, svc.ID); n++ {
		svc.ID = fmt.Sprintf("%s-%d", baseID, n)
	}

	// Normalize / auto-generate unique path.
	if strings.TrimSpace(svc.Path) == "" {
		candidate := "/" + svc.ID
		for n := 2; hasServicePath(existing, "", candidate); n++ {
			candidate = fmt.Sprintf("/%s-%d", svc.ID, n)
		}
		svc.Path = candidate
	} else {
		svc.Path = NormalizePath(svc.Path)
		if err := ValidateServicePath(svc.Path); err != nil {
			return svc, err
		}
		if hasServicePath(existing, "", svc.Path) {
			return svc, fmt.Errorf("%w: service path %s is already in use", ErrConflict, svc.Path)
		}
	}

	maxOrder := -1
	for _, s := range existing {
		if s.SortOrder > maxOrder {
			maxOrder = s.SortOrder
		}
	}
	svc.SortOrder = maxOrder + 1
	return svc, nil
}

// ApplyServicePatch validates and applies a partial update to the service with id.
func ApplyServicePatch(existing []Service, id string, patch ServicePatch, selfCheck HostCheckFunc) (Service, error) {
	idx := -1
	for i := range existing {
		if existing[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Service{}, fmt.Errorf("%w: service %s", ErrNotFound, id)
	}

	next := existing[idx]

	if patch.Name != nil {
		name := strings.TrimSpace(*patch.Name)
		if name == "" {
			return Service{}, fmt.Errorf("%w: name cannot be empty", ErrInvalidInput)
		}
		if len([]rune(name)) > MaxNameLen {
			return Service{}, fmt.Errorf("%w: name exceeds %d characters", ErrInvalidInput, MaxNameLen)
		}
		next.Name = name
	}
	if patch.Description != nil {
		desc := strings.TrimSpace(*patch.Description)
		if len([]rune(desc)) > MaxDescriptionLen {
			return Service{}, fmt.Errorf("%w: description exceeds %d characters", ErrInvalidInput, MaxDescriptionLen)
		}
		next.Description = desc
	}
	if patch.Category != nil {
		cat := strings.TrimSpace(*patch.Category)
		if len([]rune(cat)) > MaxCategoryLen {
			return Service{}, fmt.Errorf("%w: category exceeds %d characters", ErrInvalidInput, MaxCategoryLen)
		}
		next.Category = cat
	}
	if patch.Scheme != nil {
		sc := strings.ToLower(strings.TrimSpace(*patch.Scheme))
		if sc != "http" && sc != "https" && sc != SchemeStatic {
			return Service{}, fmt.Errorf("%w: scheme must be http, https, or static", ErrInvalidInput)
		}
		next.Scheme = sc
	}
	if next.Scheme == SchemeStatic {
		if patch.BackendPath != nil {
			bp, err := ValidateStaticBackendPath(*patch.BackendPath)
			if err != nil {
				return Service{}, err
			}
			next.BackendPath = bp
		} else if _, err := ValidateStaticBackendPath(next.BackendPath); err != nil {
			return Service{}, err
		}
		next.Host = "local"
		next.Port = 0
		next.WebSocket = false
		next.HealthPath = ""
	} else {
		if patch.Host != nil {
			host := strings.TrimSpace(*patch.Host)
			if err := ValidateHost(host); err != nil {
				return Service{}, err
			}
			next.Host = host
		}
		if patch.Port != nil {
			if *patch.Port < 1 || *patch.Port > 65535 {
				return Service{}, fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidInput)
			}
			next.Port = *patch.Port
		}
		if patch.BackendPath != nil {
			bp, err := ValidateBackendPath(*patch.BackendPath)
			if err != nil {
				return Service{}, err
			}
			next.BackendPath = bp
		}
		if patch.HealthPath != nil {
			hp, err := ValidateBackendPath(*patch.HealthPath)
			if err != nil {
				return Service{}, fmt.Errorf("%w: invalid health_path", ErrInvalidInput)
			}
			next.HealthPath = hp
		}
	}
	if patch.Path != nil {
		p := NormalizePath(*patch.Path)
		if err := ValidateServicePath(p); err != nil {
			return Service{}, err
		}
		if hasServicePath(existing, id, p) {
			return Service{}, fmt.Errorf("%w: service path %s is already in use", ErrConflict, p)
		}
		next.Path = p
	}
	if patch.Icon != nil {
		ic, err := ValidateServiceIcon(*patch.Icon)
		if err != nil {
			return Service{}, err
		}
		next.Icon = ic
	}
	if patch.WebSocket != nil {
		next.WebSocket = *patch.WebSocket
	}
	if patch.PreserveHost != nil {
		next.PreserveHost = *patch.PreserveHost
	}
	if patch.InsecureSkipVerify != nil {
		next.InsecureSkipVerify = *patch.InsecureSkipVerify
	}
	if patch.AccessMode != nil {
		am, err := ValidateAccessMode(*patch.AccessMode)
		if err != nil {
			return Service{}, err
		}
		next.AccessMode = am
		next.NoAuth = am == AccessPublic
	} else if patch.NoAuth != nil {
		next.NoAuth = *patch.NoAuth
		if *patch.NoAuth {
			next.AccessMode = AccessPublic
		} else if next.EffectiveAccessMode() == AccessPublic {
			next.AccessMode = AccessPrivate
		}
	} else {
		next.AccessMode = next.EffectiveAccessMode()
		next.NoAuth = next.AccessMode == AccessPublic
	}
	if patch.BWLimit != nil {
		if *patch.BWLimit < 0 {
			return Service{}, fmt.Errorf("%w: bw_limit must be >= 0", ErrInvalidInput)
		}
		next.BWLimit = *patch.BWLimit
	}
	if patch.RootPaths != nil {
		rps, err := ValidateRootPaths(*patch.RootPaths)
		if err != nil {
			return Service{}, err
		}
		if err := checkRootPathsUnique(existing, id, rps); err != nil {
			return Service{}, err
		}
		next.RootPaths = rps
	}

	if selfCheck != nil && next.Scheme != SchemeStatic {
		if err := selfCheck(next.Host, next.Port); err != nil {
			return Service{}, err
		}
	}
	return next, nil
}

// ValidateStaticBackendPath validates a local filesystem path for scheme="static" services.
// Must be a non-empty, clean, non-root absolute path without traversal or control characters.
func ValidateStaticBackendPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", fmt.Errorf("%w: static service requires a local file or directory path", ErrInvalidInput)
	}
	if strings.ContainsAny(p, "\r\n\x00") {
		return "", fmt.Errorf("%w: static path contains invalid characters", ErrInvalidInput)
	}
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("%w: static path must be an absolute path", ErrInvalidInput)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return "", fmt.Errorf("%w: static path must not contain '..'", ErrInvalidInput)
		}
	}
	trimmed := strings.TrimRight(p, "/")
	if trimmed == "" {
		return "", fmt.Errorf("%w: static path cannot be filesystem root '/'", ErrInvalidInput)
	}
	return trimmed, nil
}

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

func hasServiceID(list []Service, id string) bool {
	for _, s := range list {
		if s.ID == id {
			return true
		}
	}
	return false
}

func hasServicePath(list []Service, excludeID, p string) bool {
	for _, s := range list {
		if s.ID != excludeID && s.Path == p {
			return true
		}
	}
	return false
}

func checkRootPathsUnique(existing []Service, excludeID string, rootPaths []string) error {
	for _, other := range existing {
		if other.ID == excludeID {
			continue
		}
		for _, np := range rootPaths {
			for _, ep := range other.RootPaths {
				if np == ep {
					return fmt.Errorf("%w: root path %s is already claimed by %s", ErrConflict, np, other.ID)
				}
			}
		}
	}
	return nil
}
