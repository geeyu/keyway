package httpserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
)

const (
	passkeyChallengeTTL = 5 * time.Minute
	maxPasskeyCeremony  = 64
)

type passkeyCeremony struct {
	purpose   string // "register" or "login"
	session   *webauthn.SessionData
	expiresAt time.Time
}

type passkeyChallengeStore struct {
	mu    sync.Mutex
	items map[string]passkeyCeremony
}

func newPasskeyChallengeStore() *passkeyChallengeStore {
	return &passkeyChallengeStore{items: make(map[string]passkeyCeremony)}
}

func (c *passkeyChallengeStore) put(purpose string, sess *webauthn.SessionData) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	now := time.Now()

	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range c.items {
		if now.After(v.expiresAt) {
			delete(c.items, k)
		}
	}
	if len(c.items) >= maxPasskeyCeremony {
		// Evict the oldest-expiring entry deterministically to bound memory.
		var oldestKey string
		var oldestExp time.Time
		for k, v := range c.items {
			if oldestKey == "" || v.expiresAt.Before(oldestExp) {
				oldestKey = k
				oldestExp = v.expiresAt
			}
		}
		if oldestKey != "" {
			delete(c.items, oldestKey)
		}
	}
	c.items[id] = passkeyCeremony{
		purpose:   purpose,
		session:   sess,
		expiresAt: now.Add(passkeyChallengeTTL),
	}
	return id, nil
}

func (c *passkeyChallengeStore) take(id, expectedPurpose string) (*webauthn.SessionData, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.items[id]
	if !ok {
		return nil, false
	}
	delete(c.items, id) // Single-use anti-replay
	if entry.purpose != expectedPurpose || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.session, true
}

// webauthnOwner adapts the single Keyway owner + enrolled SQLite passkeys to webauthn.User.
type webauthnOwner struct {
	id          []byte
	username    string
	displayName string
	creds       []webauthn.Credential
}

func (u *webauthnOwner) WebAuthnID() []byte                         { return u.id }
func (u *webauthnOwner) WebAuthnName() string                       { return u.username }
func (u *webauthnOwner) WebAuthnDisplayName() string                { return u.displayName }
func (u *webauthnOwner) WebAuthnCredentials() []webauthn.Credential { return u.creds }

func (s *Server) buildWebAuthn(r *http.Request) (*webauthn.WebAuthn, error) {
	snap := s.router.Snapshot()
	displayName := snap.Settings.SiteTitle
	if displayName == "" {
		displayName = domain.DefaultSiteTitle
	}

	var origins []string
	addOrigin := func(raw string) {
		raw = strings.TrimRight(strings.TrimSpace(raw), "/")
		if raw == "" {
			return
		}
		for _, o := range origins {
			if strings.EqualFold(o, raw) {
				return
			}
		}
		origins = append(origins, raw)
	}

	rpID := ""
	pubOrigin := strings.TrimRight(strings.TrimSpace(snap.Settings.PublicOrigin), "/")
	if pubOrigin != "" {
		addOrigin(pubOrigin)
		if u, err := url.Parse(pubOrigin); err == nil && u.Hostname() != "" {
			h := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
			if net.ParseIP(h) == nil {
				rpID = h
			}
		}
	}

	// Collect candidate hostnames from Origin, X-Forwarded-Host, and Host.
	// Reverse-proxy / NAT-traversal tunnels (e.g. NodeBabyLink / frp / nginx)
	// frequently rewrite Host and strip or rewrite Origin to a loopback/LAN IP
	// (such as 127.0.0.1:1314). NEVER let a rewritten raw IP overwrite a valid
	// configured PublicOrigin domain RPID!
	var domainCandidate string
	var rawIPFallback string

	considerHost := func(hostport, scheme string) {
		hostport = strings.TrimSpace(hostport)
		if hostport == "" {
			return
		}
		h := strings.ToLower(stripHostPort(hostport))
		if h == "" {
			return
		}
		if net.ParseIP(h) != nil {
			if rawIPFallback == "" {
				rawIPFallback = h
			}
			return
		}
		if scheme == "" {
			if s.isSecure(r) && h != "localhost" {
				scheme = "https"
			} else {
				scheme = "http"
			}
		}
		addOrigin(scheme + "://" + hostport)
		if domainCandidate == "" {
			domainCandidate = h
		}
	}

	if origHdr := strings.TrimSpace(r.Header.Get("Origin")); origHdr != "" {
		if u, err := url.Parse(origHdr); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			considerHost(u.Host, u.Scheme)
		}
	}
	if s.auth.FromTrustedProxy(r) {
		if xfh := strings.TrimSpace(r.Header.Get("X-Forwarded-Host")); xfh != "" {
			first := strings.TrimSpace(strings.Split(xfh, ",")[0])
			scheme := "https"
			if xfp := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); xfp == "http" {
				scheme = "http"
			}
			considerHost(first, scheme)
		}
	}
	considerHost(r.Host, "")

	if domainCandidate != "" {
		if rpID == "" || (domainCandidate != rpID && !strings.HasSuffix(domainCandidate, "."+rpID)) {
			rpID = domainCandidate
		}
	}
	if rpID == "" {
		if rawIPFallback != "" {
			return nil, fmt.Errorf("WebAuthn 标准不支持纯 IP 地址（%s），请先在「网关设置」配置公网域名，或通过 localhost 访问后再绑定", rawIPFallback)
		}
		rpID = "localhost"
	}
	// W3C WebAuthn forbids raw IP addresses as RPID (only domains or "localhost" are valid).
	if net.ParseIP(strings.Trim(rpID, "[]")) != nil {
		if pubOrigin != "" {
			return nil, fmt.Errorf("WebAuthn 标准不支持纯 IP 地址（%s），请通过公网域名 %s 或 localhost 访问后再绑定", rpID, pubOrigin)
		}
		return nil, fmt.Errorf("WebAuthn 标准不支持纯 IP 地址（%s），请通过 HTTPS 域名或 localhost 访问后再绑定", rpID)
	}

	return webauthn.New(&webauthn.Config{
		RPDisplayName: displayName,
		RPID:          rpID,
		RPOrigins:     origins,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementPreferred,
			UserVerification: protocol.VerificationPreferred,
		},
	})
}

func (s *Server) loadWebAuthnUser() (*webauthnOwner, error) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		return nil, domain.ErrUnauthorized
	}
	pks, err := s.store.ListPasskeys()
	if err != nil {
		return nil, err
	}
	creds := make([]webauthn.Credential, 0, len(pks))
	for _, pk := range pks {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(pk.CredentialJSON), &c); err == nil {
			creds = append(creds, c)
		}
	}
	// Deterministic opaque 32-byte handle derived from session secret (never exposes secret).
	uid := sha256.Sum256([]byte("keyway-webauthn-owner|" + snap.Settings.SessionSecret))
	return &webauthnOwner{
		id:          uid[:],
		username:    snap.Owner.Username,
		displayName: snap.Owner.Username,
		creds:       creds,
	}, nil
}

// ---- Authenticated Passkey Management (/api/passkeys*) ----

func (s *Server) handleAPIPasskeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	list, err := s.store.ListPasskeys()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": list})
}

func (s *Server) handleAPIPasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	wa, err := s.buildWebAuthn(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	user, err := s.loadWebAuthnUser()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	exclude := make([]protocol.CredentialDescriptor, 0, len(user.creds))
	for _, c := range user.creds {
		exclude = append(exclude, protocol.CredentialDescriptor{
			Type:         protocol.PublicKeyCredentialType,
			CredentialID: c.ID,
		})
	}
	creation, sessData, err := wa.BeginRegistration(user, webauthn.WithExclusions(exclude))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "初始化 Passkey 注册失败"})
		return
	}
	cid, err := s.pkStore.put("register", sessData)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成校验挑战失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ceremony_id": cid,
		"options":     creation,
	})
}

func (s *Server) handleAPIPasskeyFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Name       string          `json:"name"`
		CeremonyID string          `json:"ceremony_id"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	sessData, ok := s.pkStore.take(body.CeremonyID, "register")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "注册挑战已过期，请重试"})
		return
	}
	wa, err := s.buildWebAuthn(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	user, err := s.loadWebAuthnUser()
	if err != nil {
		writeDomainError(w, err)
		return
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(body.Credential)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("凭证格式无效：%v", err)})
		return
	}
	cred, err := wa.CreateCredential(user, *sessData, parsed)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("Passkey 校验失败：%v", err)})
		return
	}
	credBytes, err := json.Marshal(cred)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "序列化凭证失败"})
		return
	}
	credID := base64.RawURLEncoding.EncodeToString(cred.ID)
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = auth.ParseDeviceLabel(r.UserAgent())
	}
	pk, err := s.store.AddPasskey(name, credID, string(credBytes))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionPasskeyAdded, pk.ID, domain.ResultOK, r, pk.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"passkey": pk})
}

func (s *Server) handleAPIPasskeyByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, domain.SystemPrefix+"/api/passkeys/")
	if id == "" || strings.Contains(id, "/") {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := s.store.DeletePasskey(id); err != nil {
		writeDomainError(w, err)
		return
	}
	s.audit(domain.ActionPasskeyRemoved, id, domain.ResultOK, r, "")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---- Public Passkey Login (/login/passkey/begin & /login/passkey/finish) ----

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !auth.SameOriginRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "跨站请求被拒绝"})
		return
	}
	rateKey := "login|" + s.auth.ClientIP(r)
	if s.loginLimiter.IsBlocked(rateKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "尝试次数过多，请 15 分钟后再试"})
		return
	}
	user, err := s.loadWebAuthnUser()
	if err != nil || len(user.creds) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "尚未绑定任何 Passkey"})
		return
	}
	wa, err := s.buildWebAuthn(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("当前域名不支持 Passkey：%v", err)})
		return
	}
	assertion, sessData, err := wa.BeginLogin(user)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "初始化 Passkey 登录失败"})
		return
	}
	cid, err := s.pkStore.put("login", sessData)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "生成登录挑战失败"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ceremony_id": cid,
		"options":     assertion,
	})
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !auth.SameOriginRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "跨站请求被拒绝"})
		return
	}
	rateKey := "login|" + s.auth.ClientIP(r)
	if s.loginLimiter.IsBlocked(rateKey) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "尝试次数过多，请 15 分钟后再试"})
		return
	}

	var body struct {
		CeremonyID string          `json:"ceremony_id"`
		Next       string          `json:"next"`
		Credential json.RawMessage `json:"credential"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeDecodeError(w, err)
		return
	}
	sessData, ok := s.pkStore.take(body.CeremonyID, "login")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "登录挑战已过期，请重试"})
		return
	}
	owner, err := s.store.GetOwner()
	if err != nil || owner == nil || !owner.Has2FA() {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "账号尚未完成安全初始化"})
		return
	}
	user, err := s.loadWebAuthnUser()
	if err != nil || len(user.creds) == 0 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "未找到可用的 Passkey"})
		return
	}
	wa, err := s.buildWebAuthn(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(body.Credential)
	if err != nil {
		s.loginLimiter.RecordFailure(rateKey)
		s.audit(domain.ActionLoginFailed, owner.Username, domain.ResultFailed, r, "invalid passkey payload")
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Passkey 响应格式无效"})
		return
	}
	cred, err := wa.ValidateLogin(user, *sessData, parsed)
	if err != nil {
		s.loginLimiter.RecordFailure(rateKey)
		s.audit(domain.ActionLoginFailed, owner.Username, domain.ResultFailed, r, "passkey verification failed")
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Passkey 验证未通过，请重试或改用密码登录"})
		return
	}

	s.loginLimiter.Reset(rateKey)
	if b, merr := json.Marshal(cred); merr == nil {
		credID := base64.RawURLEncoding.EncodeToString(cred.ID)
		_ = s.store.UpdatePasskeyUsage(credID, string(b))
	}

	s.issueTrackedSession(w, r, owner.SessionVersion)
	s.audit(domain.ActionPasskeyLogin, owner.Username, domain.ResultOK, r, auth.ParseDeviceLabel(r.UserAgent()))

	next := body.Next
	if !validNextPath(next) {
		next = domain.SystemPrefix + "/"
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect": next})
}
