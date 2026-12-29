package domain

import (
	"errors"
	"time"
)

// Sentinel errors shared across storage, auth, and HTTP layers.
var (
	ErrNotFound       = errors.New("not found")
	ErrConflict       = errors.New("already exists")
	ErrInvalidInput   = errors.New("invalid input")
	ErrAlreadySetup   = errors.New("gateway already initialized")
	ErrUnauthorized   = errors.New("unauthorized")
	ErrForbidden      = errors.New("forbidden")
	ErrSelfLoop       = errors.New("backend points back at gateway itself")
	ErrDisallowedHost = errors.New("backend host must be loopback or private network")
)

// Owner is the single administrator account stored in SQLite.
type Owner struct {
	Username       string    `json:"username"`
	PasswordHash   string    `json:"-"`
	TOTPSecret     string    `json:"-"`
	SessionVersion int64     `json:"-"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Has2FA reports whether TOTP is currently enrolled.
func (o Owner) Has2FA() bool {
	return o.TOTPSecret != ""
}

// AccessMode defines who can reach a proxied service.
type AccessMode string

// SchemeStatic marks a service backed directly by a local static file or directory
// hosted natively inside Keyway (no upstream TCP dial required).
const SchemeStatic = "static"

const (
	// AccessPrivate requires gateway owner authentication (session/Passkey/TOTP),
	// a scoped proxy access token, or a valid temporary share link.
	AccessPrivate AccessMode = "private"
	// AccessLAN allows direct LAN / private mesh requests without login, while
	// public domain traffic still requires owner authentication (or share/token).
	AccessLAN AccessMode = "lan"
	// AccessLANOnly allows direct LAN / private mesh requests without login and
	// strictly rejects all public domain traffic with 403 Forbidden.
	AccessLANOnly AccessMode = "lan_only"
	// AccessPublic allows unauthenticated HTTP access from both LAN and public domain.
	AccessPublic AccessMode = "public"
)

// Service represents one proxied backend target.
type Service struct {
	ID                 string     `json:"id"`
	Name               string     `json:"name"`
	Description        string     `json:"description,omitempty"`
	Scheme             string     `json:"scheme"` // "http" or "https"
	Host               string     `json:"host"`
	Port               int        `json:"port"`
	Path               string     `json:"path"` // e.g. "/jupyter" -> /p/jupyter/
	BackendPath        string     `json:"backend_path,omitempty"`
	WebSocket          bool       `json:"websocket"`
	PreserveHost       bool       `json:"preserve_host,omitempty"`
	InsecureSkipVerify bool       `json:"insecure_skip_verify,omitempty"`
	NoAuth             bool       `json:"no_auth,omitempty"`
	AccessMode         AccessMode `json:"access_mode"`
	RootPaths          []string   `json:"root_paths,omitempty"`
	BWLimit            int64      `json:"bw_limit,omitempty"` // bytes/sec total per service; 0 = unlimited
	Category           string     `json:"category,omitempty"`
	SortOrder          int        `json:"sort_order"`
	HealthPath         string     `json:"health_path,omitempty"`
	Icon               string     `json:"icon,omitempty"` // "" = auto favicon, "none" = monogram, "preset:<key>"
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// EffectiveAccessMode returns the normalized AccessMode for s, honoring legacy NoAuth.
func (s Service) EffectiveAccessMode() AccessMode {
	switch s.AccessMode {
	case AccessPrivate, AccessLAN, AccessLANOnly, AccessPublic:
		return s.AccessMode
	}
	if s.NoAuth {
		return AccessPublic
	}
	return AccessPrivate
}

// AccessDecision represents the canonical authorization result for a Service request.
type AccessDecision int

const (
	// AccessAllow permits the request to be forwarded.
	AccessAllow AccessDecision = iota
	// AccessRequireAuth requires owner authentication (HTTP 302 login / WS 401).
	AccessRequireAuth
	// AccessForbiddenLAN rejects public-edge traffic to a lan_only service (403).
	AccessForbiddenLAN
	// AccessForbiddenWS rejects WebSocket upgrades when WebSocket is disabled on the service (403).
	AccessForbiddenWS
)

// Authorize evaluates Keyway's 4-level access policy (private / lan / lan_only / public)
// and WebSocket gate in a single pure domain policy method.
// Unauthenticated callers never bypass WebSocket auth on public edges and never learn
// whether a private service enables WebSocket before authenticating.
func (s Service) Authorize(authed, directLAN, isWS bool) AccessDecision {
	mode := s.EffectiveAccessMode()
	if mode == AccessLANOnly && !directLAN {
		return AccessForbiddenLAN
	}
	allowed := authed
	if !allowed {
		switch mode {
		case AccessLAN, AccessLANOnly:
			allowed = directLAN
		case AccessPublic:
			allowed = !isWS || directLAN
		}
	}
	if !allowed {
		return AccessRequireAuth
	}
	if isWS && !s.WebSocket {
		return AccessForbiddenWS
	}
	return AccessAllow
}

// ServicePatch carries partial updates for an existing Service.
type ServicePatch struct {
	Name               *string     `json:"name,omitempty"`
	Description        *string     `json:"description,omitempty"`
	Scheme             *string     `json:"scheme,omitempty"`
	Host               *string     `json:"host,omitempty"`
	Port               *int        `json:"port,omitempty"`
	Path               *string     `json:"path,omitempty"`
	BackendPath        *string     `json:"backend_path,omitempty"`
	WebSocket          *bool       `json:"websocket,omitempty"`
	PreserveHost       *bool       `json:"preserve_host,omitempty"`
	InsecureSkipVerify *bool       `json:"insecure_skip_verify,omitempty"`
	NoAuth             *bool       `json:"no_auth,omitempty"`
	AccessMode         *AccessMode `json:"access_mode,omitempty"`
	RootPaths          *[]string   `json:"root_paths,omitempty"`
	BWLimit            *int64      `json:"bw_limit,omitempty"`
	Category           *string     `json:"category,omitempty"`
	HealthPath         *string     `json:"health_path,omitempty"`
	Icon               *string     `json:"icon,omitempty"`
}

// LayoutItem updates sort_order and category for a service.
type LayoutItem struct {
	ID        string `json:"id"`
	SortOrder int    `json:"sort_order"`
	Category  string `json:"category"`
}

// Settings holds gateway-wide configuration stored in SQLite.
type Settings struct {
	SiteTitle        string `json:"site_title"`
	SessionSecret    string `json:"-"`
	SessionTTL       int    `json:"session_ttl"`
	PublicOrigin     string `json:"public_origin"`
	TrustedProxy     string `json:"trusted_proxy"`
	DefaultServiceID string `json:"default_service_id"`
	SSOUserHeader    string `json:"sso_user_header"`
	SSOHMACSecret    string `json:"-"`
	SSOHMACSet       bool   `json:"sso_hmac_set"`
	VAPIDPublicKey   string `json:"vapid_public_key,omitempty"`
	VAPIDPrivateKey  string `json:"-"`
	PushHealthAlerts bool   `json:"push_health_alerts"`
	PushLoginAlerts  bool   `json:"push_login_alerts"`
}

// SettingsPatch updates mutable gateway settings.
type SettingsPatch struct {
	SiteTitle        *string `json:"site_title,omitempty"`
	SessionTTL       *int    `json:"session_ttl,omitempty"`
	PublicOrigin     *string `json:"public_origin,omitempty"`
	TrustedProxy     *string `json:"trusted_proxy,omitempty"`
	DefaultServiceID *string `json:"default_service_id,omitempty"`
	SSOUserHeader    *string `json:"sso_user_header,omitempty"`
	SSOHMACSecret    *string `json:"sso_hmac_secret,omitempty"`
	PushHealthAlerts *bool   `json:"push_health_alerts,omitempty"`
	PushLoginAlerts  *bool   `json:"push_login_alerts,omitempty"`
}

// AccessToken is a scoped non-browser bearer token for reaching proxied services
// (including WebSockets) without browser cookies or disabling auth globally.
type AccessToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	TokenHash  string     `json:"-"`
	ServiceID  string     `json:"service_id"` // empty = all services (proxy only, never console API)
	AllowWS    bool       `json:"allow_ws"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Session tracks one authenticated browser device session in SQLite.
type Session struct {
	ID             string    `json:"id"`
	SessionVersion int64     `json:"-"`
	IP             string    `json:"ip"`
	UserAgent      string    `json:"user_agent"`
	DeviceLabel    string    `json:"device_label"`
	CreatedAt      time.Time `json:"created_at"`
	LastSeenAt     time.Time `json:"last_seen_at"`
	ExpiresAt      time.Time `json:"expires_at"`
	Current        bool      `json:"current,omitempty"`
}

// Passkey stores one enrolled FIDO2 / WebAuthn credential for the single owner.
type Passkey struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	CredentialID   string     `json:"credential_id"`
	CredentialJSON string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty"`
}

// ShareNetwork controls which network origins can reach a Share (/s/<key>/).
type ShareNetwork string

const (
	// ShareNetworkPublic allows access from both public domain and LAN/mesh origins.
	ShareNetworkPublic ShareNetwork = "public"
	// ShareNetworkLAN allows direct LAN/mesh access only; public edge strictly returns 403.
	ShareNetworkLAN ShareNetwork = "lan"
)

// ShareGate describes how visitors unlock a Share (/s/<key>/).
type ShareGate string

const (
	// ShareGateOpen uses a custom readable slug (/s/<slug>/) with no passcode.
	ShareGateOpen ShareGate = "open"
	// ShareGateSecret uses a high-entropy capability key (/s/kws_<hex>/) with no passcode.
	ShareGateSecret ShareGate = "secret"
	// ShareGatePasscode requires a bcrypt-verified passcode before proxying (works with slug or secret key).
	ShareGatePasscode ShareGate = "passcode"
)

// ShareCapability controls allowed HTTP methods and WebSocket upgrades on a Share.
type ShareCapability string

const (
	// ShareCapReadOnly allows GET, HEAD, and OPTIONS only (blocks writes and WebSockets).
	ShareCapReadOnly ShareCapability = "readonly"
	// ShareCapInteractive allows all HTTP methods (including POST/PUT/PATCH/DELETE), blocks WebSockets.
	ShareCapInteractive ShareCapability = "interactive"
	// ShareCapRealtime allows all HTTP methods and WebSocket upgrades.
	ShareCapRealtime ShareCapability = "realtime"
)

// ShareTargetType identifies what upstream resource a standalone Share proxies or serves.
type ShareTargetType string

const (
	// ShareTargetService proxies an existing registered Service (optionally narrowed to TargetPath).
	ShareTargetService ShareTargetType = "service"
	// ShareTargetUpstream proxies any validated internal HTTP/HTTPS URL directly without creating a Service.
	ShareTargetUpstream ShareTargetType = "upstream"
	// ShareTargetStatic natively serves a local file or directory directly from Keyway without creating a Service.
	ShareTargetStatic ShareTargetType = "static"
)

// ShareLink is a first-class, decoupled external publication mounted natively at /s/<key>/.
// It supports polymorphic targets (Service, raw upstream URL, or local static file/dir),
// network boundary (public vs lan), access gate (open/secret/passcode), flexible lifecycle
// (permanent or custom TTL, optional max_uses), and capability enforcement (readonly/interactive/realtime).
type ShareLink struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Slug         string          `json:"slug,omitempty"`
	TargetType   ShareTargetType `json:"target_type"`
	ServiceID    string          `json:"service_id,omitempty"`
	TargetPath   string          `json:"target_path,omitempty"`
	TargetURL    string          `json:"target_url,omitempty"`
	Network      ShareNetwork    `json:"network"`
	Gate         ShareGate       `json:"gate"`
	Capability   ShareCapability `json:"capability"`
	HasPasscode  bool            `json:"has_passcode"`
	TokenHash    string          `json:"-"`
	PasscodeHash string          `json:"-"`
	AllowWS      bool            `json:"allow_ws"`
	MaxUses      int             `json:"max_uses"`
	UsedCount    int             `json:"used_count"`
	ExpiresAt    *time.Time      `json:"expires_at,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
}

// CreateShareInput carries validated fields for creating a decoupled ShareLink.
type CreateShareInput struct {
	Name       string
	Slug       string
	TargetType ShareTargetType
	ServiceID  string
	TargetPath string
	TargetURL  string
	Network    ShareNetwork
	Capability ShareCapability
	Passcode   string
	MaxUses    int
	TTL        time.Duration // 0 = permanent (never expires)
}

// IsPermanent reports whether the share has no expiration timestamp.
func (l ShareLink) IsPermanent() bool { return l.ExpiresAt == nil }

// IsExpired reports whether the share is expired at time now.
func (l ShareLink) IsExpired(now time.Time) bool {
	return l.ExpiresAt != nil && !now.Before(*l.ExpiresAt)
}

// IsExhausted reports whether the share has reached its configured max_uses cap.
func (l ShareLink) IsExhausted() bool {
	return l.MaxUses > 0 && l.UsedCount >= l.MaxUses
}

// EffectiveNetwork returns the normalized ShareNetwork (defaulting to public).
func (l ShareLink) EffectiveNetwork() ShareNetwork {
	if l.Network == ShareNetworkLAN {
		return ShareNetworkLAN
	}
	return ShareNetworkPublic
}

// EffectiveCapability returns the normalized ShareCapability (defaulting to readonly).
func (l ShareLink) EffectiveCapability() ShareCapability {
	switch l.Capability {
	case ShareCapReadOnly, ShareCapInteractive, ShareCapRealtime:
		return l.Capability
	}
	if l.AllowWS {
		return ShareCapRealtime
	}
	return ShareCapReadOnly
}

// EffectiveTargetType returns the normalized ShareTargetType (defaulting to service).
func (l ShareLink) EffectiveTargetType() ShareTargetType {
	switch l.TargetType {
	case ShareTargetService, ShareTargetUpstream, ShareTargetStatic:
		return l.TargetType
	}
	return ShareTargetService
}

// ConnectivityResult reports a live on-demand backend connectivity check.
type ConnectivityResult struct {
	Reachable   bool   `json:"reachable"`
	TCPMs       int64  `json:"tcp_ms"`
	HTTPStatus  int    `json:"http_status,omitempty"`
	HTTPMs      int64  `json:"http_ms,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Error       string `json:"error,omitempty"`
}

// PushSubscription stores a Web Push (RFC 8291/8292) subscriber endpoint for a user device.
type PushSubscription struct {
	ID          string     `json:"id"`
	Endpoint    string     `json:"endpoint"`
	P256DH      string     `json:"-"`
	Auth        string     `json:"-"`
	DeviceLabel string     `json:"device_label"`
	UserAgent   string     `json:"user_agent,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
}

// PushPayload is the JSON notification body sent to Service Workers via Web Push.
type PushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
	Icon  string `json:"icon,omitempty"`
}

// DBStats summarizes SQLite storage footprint and active record counts.
type DBStats struct {
	FileBytes         int64 `json:"file_bytes"`
	Services          int   `json:"services"`
	AuditEvents       int   `json:"audit_events"`
	ActiveSessions    int   `json:"active_sessions"`
	Passkeys          int   `json:"passkeys"`
	ActiveTokens      int   `json:"active_tokens"`
	ActiveShares      int   `json:"active_shares"`
	PushSubscriptions int   `json:"push_subscriptions"`
}

// ListeningPort represents a local TCP listening service discovered on the gateway host.
type ListeningPort struct {
	Port          int    `json:"port"`
	Bind          string `json:"bind"`
	Host          string `json:"host"`
	Process       string `json:"process,omitempty"`
	PID           int    `json:"pid,omitempty"`
	SuggestedName string `json:"suggested_name,omitempty"`
	Registered    bool   `json:"registered,omitempty"`
	ServiceName   string `json:"service_name,omitempty"`
}

// AuditAction names a security or administrative event.
type AuditAction string

const (
	ActionSetupCompleted   AuditAction = "setup_completed"
	ActionLogin            AuditAction = "login"
	ActionLoginFailed      AuditAction = "login_failed"
	ActionLoginBlocked     AuditAction = "login_blocked"
	ActionLogout           AuditAction = "logout"
	ActionTwoFAPassed      AuditAction = "2fa_passed"
	ActionTwoFAFailed      AuditAction = "2fa_failed"
	ActionTwoFAEnrolled    AuditAction = "2fa_enrolled"
	ActionTwoFARotated     AuditAction = "2fa_rotated"
	ActionTwoFAReset       AuditAction = "2fa_reset"
	ActionPasskeyAdded     AuditAction = "passkey_added"
	ActionPasskeyRemoved   AuditAction = "passkey_removed"
	ActionPasskeyLogin     AuditAction = "passkey_login"
	ActionPasswordChanged  AuditAction = "password_changed"
	ActionSessionRevoked   AuditAction = "session_revoked"
	ActionSessionsRevoked  AuditAction = "sessions_revoked"
	ActionServiceAdded     AuditAction = "service_added"
	ActionServiceUpdated   AuditAction = "service_updated"
	ActionServiceDeleted   AuditAction = "service_deleted"
	ActionServiceLayout    AuditAction = "service_layout"
	ActionTokenCreated     AuditAction = "token_created"
	ActionTokenRevoked     AuditAction = "token_revoked"
	ActionShareCreated     AuditAction = "share_created"
	ActionShareRevoked     AuditAction = "share_revoked"
	ActionSharePruned      AuditAction = "share_pruned"
	ActionSettingsUpdated  AuditAction = "settings_updated"
	ActionBackupExported   AuditAction = "backup_exported"
	ActionPushSubscribed   AuditAction = "push_subscribed"
	ActionPushUnsubscribed AuditAction = "push_unsubscribed"
	ActionPushSent         AuditAction = "push_sent"
)

// AuditResult classifies the outcome of an audited action.
type AuditResult string

const (
	ResultOK     AuditResult = "ok"
	ResultFailed AuditResult = "failed"
	ResultDenied AuditResult = "denied"
)

// AuditEvent is one row in audit_events.
type AuditEvent struct {
	ID     int64       `json:"id"`
	Time   time.Time   `json:"time"`
	Action AuditAction `json:"action"`
	Target string      `json:"target,omitempty"`
	Result AuditResult `json:"result"`
	IP     string      `json:"ip,omitempty"`
	Detail string      `json:"detail,omitempty"`
}

// AuditQuery filters and paginates audit queries.
type AuditQuery struct {
	Action string
	Result string
	Search string
	Since  time.Time
	Limit  int
	Offset int
}

// HealthState is the live probe result of a backend service, including a rolling
// latency history ring (-1 indicates down/failed sample, >=0 is latency in ms).
type HealthState struct {
	ServiceID string    `json:"service_id"`
	Status    string    `json:"status"` // "up", "down", "unknown"
	LatencyMs int64     `json:"latency_ms"`
	CheckedAt time.Time `json:"checked_at,omitempty"`
	Error     string    `json:"error,omitempty"`
	History   []int64   `json:"history,omitempty"`
}
