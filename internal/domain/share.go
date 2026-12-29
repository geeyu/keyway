package domain

import (
	"fmt"
	"net/url"
	pathpkg "path"
	"regexp"
	"strconv"
	"strings"
)

var shareSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

// ValidateShareSlug validates an optional custom share key mounted at /s/<slug>/.
func ValidateShareSlug(raw string) (string, error) {
	s := strings.ToLower(strings.Trim(strings.TrimSpace(raw), "/"))
	if s == "" {
		return "", nil
	}
	if strings.HasPrefix(s, ShareKeyPrefix) {
		return "", fmt.Errorf("%w: custom share slug cannot start with reserved prefix '%s'", ErrInvalidInput, ShareKeyPrefix)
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

// UpstreamTarget parses a ShareTargetUpstream link into a synthetic proxy Service target
// along with any single-file path scope and default query string.
func (l ShareLink) UpstreamTarget(displayName string) (svc Service, singleFileScope string, defaultQuery string, ok bool) {
	u, err := url.Parse(l.TargetURL)
	if err != nil || u.Hostname() == "" {
		return Service{}, "", "", false
	}
	port := 80
	if strings.EqualFold(u.Scheme, "https") {
		port = 443
	}
	if ps := u.Port(); ps != "" {
		if p, perr := strconv.Atoi(ps); perr == nil && p > 0 && p <= 65535 {
			port = p
		}
	}
	bp := u.Path
	if bp == "/" {
		bp = ""
	}
	if bp != "" && !strings.HasSuffix(bp, "/") && strings.Contains(pathpkg.Base(bp), ".") {
		singleFileScope = bp
	}
	return Service{
		ID:          l.ID,
		Name:        displayName,
		Scheme:      strings.ToLower(u.Scheme),
		Host:        u.Hostname(),
		Port:        port,
		BackendPath: bp,
		WebSocket:   l.EffectiveCapability() == ShareCapRealtime,
	}, singleFileScope, u.RawQuery, true
}

// ValidateSettingsPatch validates and normalizes all pure (non-DB) fields of a SettingsPatch
// into a key-value map ready for atomic persistence. Callers still verify DefaultServiceID
// existence inside the persistence transaction.
func ValidateSettingsPatch(patch SettingsPatch) (map[string]string, error) {
	updates := make(map[string]string)

	if patch.SiteTitle != nil {
		title := strings.TrimSpace(*patch.SiteTitle)
		if title == "" {
			title = DefaultSiteTitle
		}
		if len([]rune(title)) > MaxSiteTitleLen {
			return nil, fmt.Errorf("%w: site_title too long (max %d chars)", ErrInvalidInput, MaxSiteTitleLen)
		}
		updates["site_title"] = title
	}
	if patch.SessionTTL != nil {
		ttl := *patch.SessionTTL
		if ttl < MinSessionTTL || ttl > MaxSessionTTL {
			return nil, fmt.Errorf("%w: session_ttl must be between %d and %d seconds", ErrInvalidInput, MinSessionTTL, MaxSessionTTL)
		}
		updates["session_ttl"] = strconv.Itoa(ttl)
	}
	if patch.PublicOrigin != nil {
		norm, err := ValidatePublicOrigin(*patch.PublicOrigin)
		if err != nil {
			return nil, err
		}
		updates["public_origin"] = norm
	}
	if patch.TrustedProxy != nil {
		norm, err := ValidateTrustedProxy(*patch.TrustedProxy)
		if err != nil {
			return nil, err
		}
		updates["trusted_proxy"] = norm
	}
	if patch.DefaultServiceID != nil {
		updates["default_service_id"] = strings.TrimSpace(*patch.DefaultServiceID)
	}
	if patch.SSOUserHeader != nil {
		h := strings.TrimSpace(*patch.SSOUserHeader)
		if h != "" && !IsValidHeaderName(h) {
			return nil, fmt.Errorf("%w: invalid sso_user_header %q", ErrInvalidInput, h)
		}
		updates["sso_user_header"] = h
		if h == "" {
			updates["sso_hmac_secret"] = ""
		}
	}
	if patch.SSOHMACSecret != nil {
		updates["sso_hmac_secret"] = strings.TrimSpace(*patch.SSOHMACSecret)
	}
	if patch.PushHealthAlerts != nil {
		if *patch.PushHealthAlerts {
			updates["push_health_alerts"] = "1"
		} else {
			updates["push_health_alerts"] = "0"
		}
	}
	if patch.PushLoginAlerts != nil {
		if *patch.PushLoginAlerts {
			updates["push_login_alerts"] = "1"
		} else {
			updates["push_login_alerts"] = "0"
		}
	}
	return updates, nil
}
