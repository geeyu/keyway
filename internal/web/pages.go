package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"strings"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/stats"
)

// SetupPageData supplies values to /_/auth/setup.
type SetupPageData struct {
	SiteTitle string
	Username  string
	Secret    string
	Error     string
}

// AuthPageData supplies values to /_/auth/login and /_/auth/login/2fa.
type AuthPageData struct {
	SiteTitle   string
	Username    string
	Next        string
	Error       string
	HasPasskeys bool
}

// TwoFASetupPageData supplies values to /_/auth/2fa/setup.
type TwoFASetupPageData struct {
	SiteTitle string
	Secret    string
	IsRotate  bool
	Next      string
	Error     string
}

// ShareDeniedPageData supplies values to the 403 HTML page when a share request is restricted.
type ShareDeniedPageData struct {
	SiteTitle   string
	RequestPath string
	Reason      string
	LoginURL    string
}

// ShareUnlockPageData supplies values to the passcode unlock page for /s/<key>/.
type ShareUnlockPageData struct {
	SiteTitle string
	ShareName string
	ShareKey  string
	Next      string
	Error     string
}

// AppQuickItem is a lightweight service entry for switching apps inside /_/app/<slug>.
type AppQuickItem struct {
	ID      string
	Name    string
	Slug    string
	AppURL  string
	IconURL string
	Current bool
}

// AppShellPageData supplies values to the standalone full-screen PWA App Shell (/_/app/<slug>).
type AppShellPageData struct {
	SiteTitle        string
	Service          domain.Service
	Slug             string
	ProxyURL         string
	AppURL           string
	PublicAppURL     string
	LANAppURL        string
	ManifestURL      string
	Icon192URL       string
	IsOwner          bool
	CanShare         bool
	AccessLabel      string
	AccessBadgeClass string
	OtherServices    []AppQuickItem
}

// ConsoleBootData is serialized into window.__KEYWAY_BOOT__ on /_/.
type ConsoleBootData struct {
	SiteTitle    string                        `json:"site_title"`
	Username     string                        `json:"username"`
	Version      string                        `json:"version"`
	Port         int                           `json:"port"`
	AssetBase    string                        `json:"asset_base"`
	LANOrigins   []string                      `json:"lan_origins,omitempty"`
	Services     []domain.Service              `json:"services"`
	ActiveShares int                           `json:"active_shares"`
	Health       map[string]domain.HealthState `json:"health"`
	Stats        stats.Snapshot                `json:"stats"`
	Settings     domain.Settings               `json:"settings"`
}

type pageEnvelope struct {
	PageTitle    string
	SiteTitle    string
	AssetBase    string
	AssetVersion string
	Data         any
}

func (r *Renderer) render(w http.ResponseWriter, status int, tplName, pageTitle, siteTitle string, data any) {
	if siteTitle == "" {
		siteTitle = domain.DefaultSiteTitle
	}
	var buf bytes.Buffer
	err := r.templates[tplName].ExecuteTemplate(&buf, "base", pageEnvelope{
		PageTitle:    pageTitle,
		SiteTitle:    siteTitle,
		AssetBase:    r.assetBase,
		AssetVersion: r.assetsVersion,
		Data:         data,
	})
	if err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (r *Renderer) RenderSetup(w http.ResponseWriter, status int, data SetupPageData) {
	r.render(w, status, "setup.html", "初始化网关", data.SiteTitle, data)
}

func (r *Renderer) RenderLogin(w http.ResponseWriter, status int, data AuthPageData) {
	r.render(w, status, "login.html", "登录", data.SiteTitle, data)
}

func (r *Renderer) RenderTwoFA(w http.ResponseWriter, status int, data AuthPageData) {
	r.render(w, status, "twofa.html", "两步验证", data.SiteTitle, data)
}

func (r *Renderer) RenderTwoFASetup(w http.ResponseWriter, status int, data TwoFASetupPageData) {
	title := "绑定两步验证"
	if data.IsRotate {
		title = "更换两步验证"
	}
	r.render(w, status, "twofa_setup.html", title, data.SiteTitle, data)
}

func (r *Renderer) RenderConsole(w http.ResponseWriter, status int, data ConsoleBootData) {
	if data.SiteTitle == "" {
		data.SiteTitle = domain.DefaultSiteTitle
	}
	data.AssetBase = r.assetBase
	if data.Services == nil {
		data.Services = []domain.Service{}
	}
	if data.Health == nil {
		data.Health = map[string]domain.HealthState{}
	}
	escSite := html.EscapeString(data.SiteTitle)
	headLinks := fmt.Sprintf(
		`<link rel="manifest" href="/manifest.webmanifest?v=%s" crossorigin="use-credentials">`+"\n"+
			`  <link rel="icon" type="image/png" sizes="64x64" href="%s/img/favicon-64.png">`+"\n"+
			`  <link rel="icon" type="image/png" sizes="192x192" href="%s/img/icon-192.png">`+"\n"+
			`  <link rel="apple-touch-icon" sizes="180x180" href="%s/img/apple-touch-icon.png">`,
		r.assetsVersion, r.assetBase, r.assetBase, r.assetBase,
	)
	bootScript := `<script>window.__KEYWAY_BOOT__ = ` + string(marshalSafeScriptJSON(data)) + `;</script>`

	rendered := strings.NewReplacer(
		"__KEYWAY_SITE_TITLE__", escSite,
		"__KEYWAY_PAGE_TITLE__", "控制台 — "+escSite,
		"<!--KEYWAY_HEAD_LINKS-->", headLinks,
		"<!--KEYWAY_BOOT_SCRIPT-->", bootScript,
	).Replace(r.spaIndexHTML)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(rendered))
}

func (r *Renderer) RenderNotFound(w http.ResponseWriter, status int, siteTitle string) {
	r.render(w, status, "notfound.html", "页面不存在", siteTitle, nil)
}

func (r *Renderer) RenderShareDenied(w http.ResponseWriter, status int, data ShareDeniedPageData) {
	if data.LoginURL == "" {
		data.LoginURL = "/_/auth/login"
	}
	w.Header().Set("Cache-Control", "no-store")
	r.render(w, status, "share_denied.html", "无权访问当前路径", data.SiteTitle, data)
}

func (r *Renderer) RenderShareUnlock(w http.ResponseWriter, status int, data ShareUnlockPageData) {
	title := "需要访问口令"
	if data.ShareName != "" {
		title = data.ShareName + " — 口令验证"
	}
	w.Header().Set("Cache-Control", "no-store")
	r.render(w, status, "share_unlock.html", title, data.SiteTitle, data)
}

// RenderAppShell renders the standalone full-screen PWA App Shell for /_/app/<slug>.
func (r *Renderer) RenderAppShell(w http.ResponseWriter, data AppShellPageData) {
	if data.SiteTitle == "" {
		data.SiteTitle = domain.DefaultSiteTitle
	}
	t, ok := r.templates["app_shell.html"]
	if !ok {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	vm := struct {
		AssetBase string
		Data      AppShellPageData
	}{
		AssetBase: r.assetBase,
		Data:      data,
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, vm); err != nil {
		http.Error(w, "template render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func marshalSafeScriptJSON(v any) template.JS {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	s := string(b)
	s = strings.ReplaceAll(s, "<", `\u003c`)
	s = strings.ReplaceAll(s, ">", `\u003e`)
	s = strings.ReplaceAll(s, "&", `\u0026`)
	s = strings.ReplaceAll(s, "\u2028", `\u2028`)
	s = strings.ReplaceAll(s, "\u2029", `\u2029`)
	return template.JS(s) //nolint:gosec // JSON-marshaled & script-escaped
}
