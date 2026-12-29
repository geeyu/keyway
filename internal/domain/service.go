package domain

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	pathSegmentRe = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)
	slugStripRe   = regexp.MustCompile(`[^a-z0-9_-]`)
	slugDashRe    = regexp.MustCompile(`-+`)
	iconRe        = regexp.MustCompile(`^(?:|none|preset:[a-z0-9-]{1,32})$`)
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
		if err := ValidateHostSyntax(svc.Host); err != nil {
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
	} else {
		if patch.Host != nil {
			next.Host = strings.TrimSpace(*patch.Host)
		}
		if next.Host == "" || next.Host == "local" {
			if patch.Host == nil {
				return Service{}, fmt.Errorf("%w: host is required when switching from static to %s", ErrInvalidInput, next.Scheme)
			}
		}
		if err := ValidateHostSyntax(next.Host); err != nil {
			return Service{}, err
		}
		if patch.Port != nil {
			next.Port = *patch.Port
		}
		if next.Port < 1 || next.Port > 65535 {
			return Service{}, fmt.Errorf("%w: port must be between 1 and 65535", ErrInvalidInput)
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

	if next.Scheme == SchemeStatic {
		next.Host = "local"
		next.Port = 0
		next.WebSocket = false
		next.PreserveHost = false
		next.InsecureSkipVerify = false
		next.HealthPath = ""
	} else if selfCheck != nil {
		if err := selfCheck(next.Host, next.Port); err != nil {
			return Service{}, err
		}
	}
	return next, nil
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
