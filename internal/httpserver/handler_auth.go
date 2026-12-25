package httpserver

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/web"
)

const loginErrMsg = "用户名或密码错误"

func (s *Server) handleLoginRoute(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner == nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}

	if r.Method == http.MethodPost {
		if !auth.SameOriginRequest(r) {
			setGatewaySecurityHeaders(w)
			s.web.RenderLogin(w, http.StatusForbidden, web.AuthPageData{
				SiteTitle: snap.Settings.SiteTitle,
				Error:     "跨站登录请求被拒绝",
			})
			return
		}
		// If already authenticated in Keyway and the form originated from a proxied
		// backend page (/p/...), forward POST /login to that backend.
		if s.tryForwardBackendLogin(w, r) {
			return
		}
		s.handleLoginPost(w, r)
		return
	}

	// GET /login while already authenticated: if coming from a proxied backend,
	// forward to it; otherwise go straight to the console.
	if sess := s.currentSession(r); sess.Valid {
		if s.handleRefererProxy(w, r) || s.handleRouteCookieProxy(w, r) {
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	next := r.URL.Query().Get("next")
	if !validNextPath(next) {
		next = ""
	}
	setGatewaySecurityHeaders(w)
	s.web.RenderLogin(w, http.StatusOK, web.AuthPageData{
		SiteTitle:   snap.Settings.SiteTitle,
		Next:        next,
		HasPasskeys: s.hasPasskeys(),
	})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	siteTitle := snap.Settings.SiteTitle

	if err := r.ParseForm(); err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderLogin(w, http.StatusBadRequest, web.AuthPageData{SiteTitle: siteTitle, Error: "登录请求解析失败"})
		return
	}

	ip := s.auth.ClientIP(r)
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	next := r.FormValue("next")
	if !validNextPath(next) {
		next = ""
	}

	rateKey := "login|" + ip
	if s.loginLimiter.IsBlocked(rateKey) {
		s.audit(domain.ActionLoginBlocked, username, domain.ResultDenied, r, "rate limited")
		if snap.Settings.PushLoginAlerts {
			s.sendPushAsync(domain.PushPayload{
				Title: "🛡️ 登录触发频率限制",
				Body:  "来源 IP " + ip + " 多次登录失败，已临时封禁 15 分钟。",
				URL:   "/#audit",
				Tag:   "login-blocked-" + ip,
			})
		}
		setGatewaySecurityHeaders(w)
		s.web.RenderLogin(w, http.StatusTooManyRequests, web.AuthPageData{
			SiteTitle: siteTitle,
			Username:  username,
			Next:      next,
			Error:     "尝试次数过多，请 15 分钟后再试",
		})
		return
	}

	// Always read owner fresh from SQLite on login so CLI passwd/2fa-reset takes effect immediately.
	owner, err := s.store.GetOwner()
	if err != nil || owner == nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}

	expectedHash := ""
	if username == owner.Username {
		expectedHash = owner.PasswordHash
	}
	if !auth.VerifyPasswordTimingSafe(password, expectedHash) {
		s.loginLimiter.RecordFailure(rateKey)
		s.audit(domain.ActionLoginFailed, username, domain.ResultFailed, r, "invalid credentials")
		setGatewaySecurityHeaders(w)
		s.web.RenderLogin(w, http.StatusUnauthorized, web.AuthPageData{
			SiteTitle:   siteTitle,
			Username:    username,
			Next:        next,
			Error:       loginErrMsg,
			HasPasskeys: s.hasPasskeys(),
		})
		return
	}

	s.loginLimiter.Reset(rateKey)
	secure := s.isSecure(r)
	dest := next
	if dest == "" {
		dest = "/"
	}

	// Strictly separate pending cookie purposes:
	// - Has2FA() == true  -> Purpose2FAVerify (can ONLY hit /login/2fa)
	// - Has2FA() == false -> Purpose2FAEnroll (after CLI 2fa-reset; can ONLY hit /2fa/setup)
	if owner.Has2FA() {
		w.Header().Add("Set-Cookie", s.auth.SetPendingCookie(auth.Purpose2FAVerify, owner.SessionVersion, pendingTTLSeconds, secure))
		http.Redirect(w, r, "/login/2fa?next="+url.QueryEscape(dest), http.StatusFound)
		return
	}

	w.Header().Add("Set-Cookie", s.auth.SetPendingCookie(auth.Purpose2FAEnroll, owner.SessionVersion, pendingTTLSeconds, secure))
	http.Redirect(w, r, "/2fa/setup?next="+url.QueryEscape(dest), http.StatusFound)
}

func (s *Server) handleTwoFA(w http.ResponseWriter, r *http.Request) {
	owner, err := s.store.GetOwner()
	if err != nil || owner == nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	siteTitle := s.router.Snapshot().Settings.SiteTitle

	if r.Method == http.MethodPost {
		if !auth.SameOriginRequest(r) {
			setGatewaySecurityHeaders(w)
			s.web.RenderTwoFA(w, http.StatusForbidden, web.AuthPageData{SiteTitle: siteTitle, Error: "跨站请求被拒绝"})
			return
		}
		s.handleTwoFAPost(w, r, owner, siteTitle)
		return
	}

	if !owner.Has2FA() || !s.auth.ValidatePending(r.Header.Get("Cookie"), auth.Purpose2FAVerify, owner.SessionVersion) {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	next := r.URL.Query().Get("next")
	if !validNextPath(next) {
		next = ""
	}
	setGatewaySecurityHeaders(w)
	s.web.RenderTwoFA(w, http.StatusOK, web.AuthPageData{SiteTitle: siteTitle, Next: next})
}

func (s *Server) handleTwoFAPost(w http.ResponseWriter, r *http.Request, owner *domain.Owner, siteTitle string) {
	if err := r.ParseForm(); err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFA(w, http.StatusBadRequest, web.AuthPageData{SiteTitle: siteTitle, Error: "请求解析失败"})
		return
	}
	next := r.FormValue("next")
	if !validNextPath(next) {
		next = ""
	}

	if !owner.Has2FA() || !s.auth.ValidatePending(r.Header.Get("Cookie"), auth.Purpose2FAVerify, owner.SessionVersion) {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(next), http.StatusFound)
		return
	}

	rateKey := "2fa|" + s.auth.ClientIP(r)
	if s.totpLimiter.IsBlocked(rateKey) {
		s.audit(domain.ActionTwoFAFailed, owner.Username, domain.ResultDenied, r, "rate limited")
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFA(w, http.StatusTooManyRequests, web.AuthPageData{
			SiteTitle: siteTitle,
			Next:      next,
			Error:     "验证尝试过多，请 15 分钟后再试",
		})
		return
	}

	code := strings.TrimSpace(r.FormValue("code"))
	if !s.auth.VerifyTOTP(owner.TOTPSecret, code, time.Now()) {
		s.totpLimiter.RecordFailure(rateKey)
		s.audit(domain.ActionTwoFAFailed, owner.Username, domain.ResultFailed, r, "wrong or replayed TOTP")
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFA(w, http.StatusUnauthorized, web.AuthPageData{
			SiteTitle: siteTitle,
			Next:      next,
			Error:     "动态码错误、已过期或已使用",
		})
		return
	}

	s.totpLimiter.Reset(rateKey)
	s.audit(domain.ActionTwoFAPassed, owner.Username, domain.ResultOK, r, "")
	s.audit(domain.ActionLogin, owner.Username, domain.ResultOK, r, "session issued")
	if ip := s.auth.ClientIP(r); s.router.Snapshot().Settings.PushLoginAlerts && !isLoopbackIP(ip) {
		s.sendPushAsync(domain.PushPayload{
			Title: "🔐 新设备登录通知",
			Body:  auth.ParseDeviceLabel(r.UserAgent()) + "（" + ip + "）已通过两步验证登录。",
			URL:   "/#security",
			Tag:   "login-ok-" + ip,
		})
	}

	secure := s.isSecure(r)
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.PendingCookieName, secure))
	s.issueTrackedSession(w, r, owner.SessionVersion)
	if next == "" {
		next = "/"
	}
	http.Redirect(w, r, next, http.StatusFound)
}

type setupAuthMode int

const (
	setupModeDenied setupAuthMode = iota
	setupModeFirstBootstrap
	setupModeForcedEnroll // after CLI 2fa-reset; owner.Has2FA() MUST be false
	setupModeRotate       // logged-in owner rotating TOTP
)

// resolveSetupMode enforces airtight 2FA enrollment authorization:
//   - Owner missing -> FirstBootstrap (for /2fa/qr during /setup)
//   - Valid full session -> Rotate
//   - Pending cookie with Purpose2FAEnroll AND live DB owner.Has2FA() == false -> ForcedEnroll
//   - Anything else (including Purpose2FAVerify!) -> Denied
func (s *Server) resolveSetupMode(r *http.Request, owner *domain.Owner) (setupAuthMode, string, int64) {
	if owner == nil {
		return setupModeFirstBootstrap, auth.PurposeFirstSetup, 0
	}
	cookieHdr := r.Header.Get("Cookie")
	if sess := s.auth.ValidateSession(cookieHdr, owner.SessionVersion); sess.Valid {
		return setupModeRotate, auth.Purpose2FAEnroll, owner.SessionVersion
	}
	if !owner.Has2FA() && s.auth.ValidatePending(cookieHdr, auth.Purpose2FAEnroll, owner.SessionVersion) {
		return setupModeForcedEnroll, auth.Purpose2FAEnroll, owner.SessionVersion
	}
	return setupModeDenied, "", 0
}

func (s *Server) handleTwoFASetup(w http.ResponseWriter, r *http.Request) {
	owner, err := s.store.GetOwner()
	if err != nil || owner == nil {
		http.Redirect(w, r, "/setup", http.StatusFound)
		return
	}
	mode, purpose, ver := s.resolveSetupMode(r, owner)
	if mode == setupModeDenied {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	siteTitle := s.router.Snapshot().Settings.SiteTitle
	isRotate := mode == setupModeRotate

	if r.Method == http.MethodPost {
		if !auth.SameOriginRequest(r) {
			setGatewaySecurityHeaders(w)
			s.web.RenderTwoFASetup(w, http.StatusForbidden, web.TwoFASetupPageData{
				SiteTitle: siteTitle,
				IsRotate:  isRotate,
				Error:     "跨站请求被拒绝",
			})
			return
		}
		s.handleTwoFASetupPost(w, r, owner, mode, purpose, ver, siteTitle)
		return
	}

	next := r.URL.Query().Get("next")
	if !validNextPath(next) {
		next = ""
	}

	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFASetup(w, http.StatusInternalServerError, web.TwoFASetupPageData{
			SiteTitle: siteTitle,
			IsRotate:  isRotate,
			Error:     "生成密钥失败",
		})
		return
	}
	w.Header().Add("Set-Cookie", s.auth.SetSetupCookie(purpose, secret, ver, setupTTLSeconds, s.isSecure(r)))
	setGatewaySecurityHeaders(w)
	s.web.RenderTwoFASetup(w, http.StatusOK, web.TwoFASetupPageData{
		SiteTitle: siteTitle,
		Secret:    secret,
		IsRotate:  isRotate,
		Next:      next,
	})
}

func (s *Server) handleTwoFASetupPost(w http.ResponseWriter, r *http.Request, owner *domain.Owner, mode setupAuthMode, purpose string, ver int64, siteTitle string) {
	isRotate := mode == setupModeRotate
	if err := r.ParseForm(); err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFASetup(w, http.StatusBadRequest, web.TwoFASetupPageData{SiteTitle: siteTitle, IsRotate: isRotate, Error: "表单解析失败"})
		return
	}
	next := r.FormValue("next")
	if !validNextPath(next) {
		next = ""
	}

	rateKey := "2fa_setup|" + s.auth.ClientIP(r)
	if s.totpLimiter.IsBlocked(rateKey) {
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFASetup(w, http.StatusTooManyRequests, web.TwoFASetupPageData{
			SiteTitle: siteTitle,
			IsRotate:  isRotate,
			Next:      next,
			Error:     "尝试次数过多，请稍后再试",
		})
		return
	}

	secret, ok := s.auth.ValidateSetup(r.Header.Get("Cookie"), purpose, ver)
	if !ok {
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFASetup(w, http.StatusUnauthorized, web.TwoFASetupPageData{
			SiteTitle: siteTitle,
			IsRotate:  isRotate,
			Next:      next,
			Error:     "绑定会话已过期，请刷新页面重新生成二维码",
		})
		return
	}

	// Rotating an existing 2FA secret requires re-confirming current password.
	if isRotate {
		currentPw := r.FormValue("current_password")
		if !auth.VerifyPasswordTimingSafe(currentPw, owner.PasswordHash) {
			s.totpLimiter.RecordFailure(rateKey)
			setGatewaySecurityHeaders(w)
			s.web.RenderTwoFASetup(w, http.StatusUnauthorized, web.TwoFASetupPageData{
				SiteTitle: siteTitle,
				Secret:    secret,
				IsRotate:  true,
				Next:      next,
				Error:     "当前密码不正确",
			})
			return
		}
	}

	code := strings.TrimSpace(r.FormValue("code"))
	if !s.auth.VerifyTOTP(secret, code, time.Now()) {
		s.totpLimiter.RecordFailure(rateKey)
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFASetup(w, http.StatusUnauthorized, web.TwoFASetupPageData{
			SiteTitle: siteTitle,
			Secret:    secret,
			IsRotate:  isRotate,
			Next:      next,
			Error:     "6 位动态码无效或已过期，请重试",
		})
		return
	}

	s.totpLimiter.Reset(rateKey)
	newVer, err := s.store.UpdateOwnerTOTP(secret, isRotate)
	if err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderTwoFASetup(w, http.StatusInternalServerError, web.TwoFASetupPageData{
			SiteTitle: siteTitle,
			Secret:    secret,
			IsRotate:  isRotate,
			Next:      next,
			Error:     "保存两步验证密钥失败",
		})
		return
	}
	if isRotate {
		_ = s.store.ClearTrackedSessions()
		s.sessTrack.clear()
	}
	_ = s.Reload()

	secure := s.isSecure(r)
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.SetupCookieName, secure))
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.PendingCookieName, secure))
	s.issueTrackedSession(w, r, newVer)

	if isRotate {
		s.audit(domain.ActionTwoFARotated, owner.Username, domain.ResultOK, r, "TOTP secret rotated")
	} else {
		s.audit(domain.ActionTwoFAEnrolled, owner.Username, domain.ResultOK, r, "mandatory 2FA enrolled")
		s.audit(domain.ActionLogin, owner.Username, domain.ResultOK, r, "session issued after enrollment")
	}

	if next == "" {
		next = "/"
	}
	http.Redirect(w, r, next, http.StatusFound)
}

// handleTwoFAQr renders the QR PNG for all three valid enrollment flows:
// first-run /setup, forced 2FA enrollment, and logged-in TOTP rotation.
func (s *Server) handleTwoFAQr(w http.ResponseWriter, r *http.Request) {
	owner, err := s.store.GetOwner()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	mode, purpose, ver := s.resolveSetupMode(r, owner)
	if mode == setupModeDenied {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	secret, ok := s.auth.ValidateSetup(r.Header.Get("Cookie"), purpose, ver)
	if !ok {
		http.Error(w, "invalid setup session", http.StatusBadRequest)
		return
	}
	label := "owner"
	if owner != nil && owner.Username != "" {
		label = owner.Username
	}
	png, err := qrcode.Encode(auth.TOTPURI(label, secret), qrcode.Medium, 256)
	if err != nil {
		http.Error(w, "qr generation failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !auth.SameOriginRequest(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if sess := s.currentSession(r); sess.Valid {
		if sess.SessionID != "" {
			_ = s.store.RevokeSession(sess.SessionID)
			s.sessTrack.invalidate(sess.SessionID)
		}
		owner := s.router.Snapshot().Owner
		target := ""
		if owner != nil {
			target = owner.Username
		}
		s.audit(domain.ActionLogout, target, domain.ResultOK, r, "")
	}
	secure := s.isSecure(r)
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.SessionCookieName, secure))
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.PendingCookieName, secure))
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.SetupCookieName, secure))
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.ShareCookieName, secure))
	for _, c := range auth.ClearRouteCookies(r.Header.Get("Cookie"), secure) {
		w.Header().Add("Set-Cookie", c)
	}
	http.Redirect(w, r, "/login", http.StatusFound)
}
