package httpserver

import (
	"net/http"
	"strings"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/web"
)

// handleSetup serves the first-run setup wizard when no owner account exists yet.
// Once initialized, /setup immediately redirects to /login and refuses all POSTs.
func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	snap := s.router.Snapshot()
	if snap.Owner != nil {
		http.Redirect(w, r, domain.SystemPrefix+"/auth/login", http.StatusFound)
		return
	}

	siteTitle := snap.Settings.SiteTitle
	if r.Method == http.MethodPost {
		if !auth.SameOriginRequest(r) {
			setGatewaySecurityHeaders(w)
			s.web.RenderSetup(w, http.StatusForbidden, web.SetupPageData{
				SiteTitle: siteTitle,
				Error:     "请求来源校验失败",
			})
			return
		}
		s.handleSetupPost(w, r, siteTitle)
		return
	}

	// Reuse an existing valid setup secret cookie if the user refreshed the page.
	secret, ok := s.auth.ValidateSetup(r.Header.Get("Cookie"), auth.PurposeFirstSetup, 0)
	if !ok {
		var err error
		secret, err = auth.GenerateTOTPSecret()
		if err != nil {
			setGatewaySecurityHeaders(w)
			s.web.RenderSetup(w, http.StatusInternalServerError, web.SetupPageData{
				SiteTitle: siteTitle,
				Error:     "生成 TOTP 密钥失败，请重试",
			})
			return
		}
		w.Header().Add("Set-Cookie", s.auth.SetSetupCookie(auth.PurposeFirstSetup, secret, 0, setupTTLSeconds, s.isSecure(r)))
	}

	setGatewaySecurityHeaders(w)
	s.web.RenderSetup(w, http.StatusOK, web.SetupPageData{
		SiteTitle: siteTitle,
		Username:  "owner",
		Secret:    secret,
	})
}

func (s *Server) handleSetupPost(w http.ResponseWriter, r *http.Request, siteTitle string) {
	if err := r.ParseForm(); err != nil {
		setGatewaySecurityHeaders(w)
		s.web.RenderSetup(w, http.StatusBadRequest, web.SetupPageData{SiteTitle: siteTitle, Error: "表单解析失败"})
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	if username == "" {
		username = "owner"
	}
	password := r.FormValue("password")
	confirm := r.FormValue("confirm_password")
	code := strings.TrimSpace(r.FormValue("code"))

	secret, ok := s.auth.ValidateSetup(r.Header.Get("Cookie"), auth.PurposeFirstSetup, 0)
	if !ok {
		newSec, _ := auth.GenerateTOTPSecret()
		w.Header().Add("Set-Cookie", s.auth.SetSetupCookie(auth.PurposeFirstSetup, newSec, 0, setupTTLSeconds, s.isSecure(r)))
		setGatewaySecurityHeaders(w)
		s.web.RenderSetup(w, http.StatusUnauthorized, web.SetupPageData{
			SiteTitle: siteTitle,
			Username:  username,
			Secret:    newSec,
			Error:     "初始化会话已过期，已重新生成二维码，请重新扫码绑定",
		})
		return
	}

	renderErr := func(status int, msg string) {
		setGatewaySecurityHeaders(w)
		s.web.RenderSetup(w, status, web.SetupPageData{
			SiteTitle: siteTitle,
			Username:  username,
			Secret:    secret,
			Error:     msg,
		})
	}

	if !domain.IsValidUsername(username) {
		renderErr(http.StatusBadRequest, "用户名需以字母或下划线开头，仅含字母、数字、_ 和 -（最长 32 位）")
		return
	}
	if err := domain.ValidatePassword(password); err != nil {
		renderErr(http.StatusBadRequest, "密码长度需在 8–72 字节之间")
		return
	}
	if password != confirm {
		renderErr(http.StatusBadRequest, "两次输入的密码不一致")
		return
	}
	if !s.auth.VerifyTOTP(secret, code, time.Now()) {
		renderErr(http.StatusUnauthorized, "6 位动态码无效或已过期，请核对手机时间后重试")
		return
	}

	hash, err := auth.HashPassword(password)
	if err != nil {
		renderErr(http.StatusInternalServerError, "密码加密失败")
		return
	}
	owner, err := s.store.InitOwner(username, hash, secret)
	if err != nil {
		if err == domain.ErrAlreadySetup {
			http.Redirect(w, r, domain.SystemPrefix+"/auth/login", http.StatusFound)
			return
		}
		renderErr(http.StatusInternalServerError, "保存账号失败，请检查数据目录权限")
		return
	}

	_ = s.Reload()
	s.audit(domain.ActionSetupCompleted, owner.Username, domain.ResultOK, r, "owner initialized with TOTP")

	secure := s.isSecure(r)
	w.Header().Add("Set-Cookie", auth.ClearCookie(auth.SetupCookieName, secure))
	s.issueTrackedSession(w, r, owner.SessionVersion)
	http.Redirect(w, r, domain.SystemPrefix+"/", http.StatusFound)
}
