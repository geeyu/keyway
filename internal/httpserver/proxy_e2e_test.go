package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
)

func backendHostPort(t *testing.T, ts *httptest.Server) (string, int) {
	t.Helper()
	h, pStr, err := net.SplitHostPort(strings.TrimPrefix(ts.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := strconv.Atoi(pStr)
	if err != nil {
		t.Fatal(err)
	}
	return h, p
}

func TestProxyE2ERewritingSSOCookieStrippingAndTokens(t *testing.T) {
	var gotPath, gotCookie, gotSSO, gotSSOSig, gotPrefix, gotOrigin string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotCookie = r.Header.Get("Cookie")
		gotSSO = r.Header.Get("X-Authenticated-User")
		gotSSOSig = r.Header.Get("X-Authenticated-User-Signature")
		gotPrefix = r.Header.Get("X-Forwarded-Prefix")
		gotOrigin = r.Header.Get("Origin")

		if r.URL.Path == "/redir" {
			http.Redirect(w, r, "/target", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>App</title></head><body><header>H</header></body></html>`))
	}))
	defer backend.Close()
	bHost, bPort := backendHostPort(t, backend)

	srv, st, secret := newTestServer(t, true)
	ssoHdr := "X-Authenticated-User"
	ssoKey := "shared-hmac-secret"
	if _, err := st.UpdateSettings(domain.SettingsPatch{
		SSOUserHeader: &ssoHdr,
		SSOHMACSecret: &ssoKey,
	}); err != nil {
		t.Fatal(err)
	}

	svc, err := st.AddService(domain.Service{
		Name:      "App",
		Host:      bHost,
		Port:      bPort,
		Path:      "/app",
		WebSocket: true,
		RootPaths: []string{"/hook"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	pubSvc, err := st.AddService(domain.Service{
		Name:   "Public",
		Host:   bHost,
		Port:   bPort,
		Path:   "/pub",
		NoAuth: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateSettings(domain.SettingsPatch{DefaultServiceID: &svc.ID}); err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()

	h := srv.Handler()
	sess := loginSessionCookie(t, srv, secret)

	// 1. Authenticated /p/app/hello: injects <base>, strips ALL gateway cookies, sets signed SSO header.
	req := httptest.NewRequest(http.MethodGet, "/p/app/hello", nil)
	req.Host = "gw.local:1314"
	req.Header.Set("Cookie", sess+"; kw_pending=leak1; kw_setup=leak2; app_pref=keep")
	req.Header.Set("Origin", "http://gw.local:1314")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("proxy /p/app/hello = %d body=%s", rr.Code, rr.Body.String())
	}
	if gotPath != "/hello" {
		t.Fatalf("backend path = %q, want /hello", gotPath)
	}
	if gotCookie != "app_pref=keep" {
		t.Fatalf("leaked gateway cookies to backend: %q", gotCookie)
	}
	if gotSSO != "geeyu" {
		t.Fatalf("SSO header = %q, want geeyu", gotSSO)
	}
	mac := hmac.New(sha256.New, []byte(ssoKey))
	mac.Write([]byte(proxy.SSOSignaturePrefix + "geeyu"))
	wantSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if gotSSOSig != wantSig {
		t.Fatalf("SSO signature mismatch: got %q want %q", gotSSOSig, wantSig)
	}
	if gotPrefix != "/p/app" {
		t.Fatalf("X-Forwarded-Prefix = %q, want /p/app", gotPrefix)
	}
	if !strings.HasPrefix(gotOrigin, "http://"+bHost+":") {
		t.Fatalf("Origin not rewritten to backend authority: %q", gotOrigin)
	}
	if !strings.Contains(rr.Body.String(), `<base href="/p/app/">`) {
		t.Fatalf("missing <base> tag in HTML: %s", rr.Body.String())
	}

	// 2. Redirect Location rewriting stays under /p/app.
	reqRedir := httptest.NewRequest(http.MethodGet, "/p/app/redir", nil)
	reqRedir.Header.Set("Cookie", sess)
	rrRedir := httptest.NewRecorder()
	h.ServeHTTP(rrRedir, reqRedir)
	if rrRedir.Code != http.StatusFound || rrRedir.Header().Get("Location") != "/p/app/target" {
		t.Fatalf("redirect = %d loc=%q", rrRedir.Code, rrRedir.Header().Get("Location"))
	}

	// 3. Anonymous no_auth /p/pub/ preserves proper "/p/pub" prefix (no double slash!) and sends NO SSO header.
	reqPub := httptest.NewRequest(http.MethodGet, "/p/pub/", nil)
	reqPub.Header.Set("Origin", "https://external.example")
	rrPub := httptest.NewRecorder()
	h.ServeHTTP(rrPub, reqPub)
	if rrPub.Code != http.StatusOK {
		t.Fatalf("no_auth /p/pub/ = %d body=%s", rrPub.Code, rrPub.Body.String())
	}
	if gotPrefix != "/p/pub" {
		t.Fatalf("no_auth X-Forwarded-Prefix = %q, want /p/pub", gotPrefix)
	}
	if gotSSO != "" || gotOrigin != "" {
		t.Fatalf("no_auth leaked SSO (%q) or Origin (%q)", gotSSO, gotOrigin)
	}
	if !strings.Contains(rrPub.Body.String(), `<base href="/p/pub/">`) {
		t.Fatalf("no_auth base href broken: %s", rrPub.Body.String())
	}

	// 4. Scoped Access Token authenticates /p/app/ without browser cookies.
	_, rawToken, err := st.CreateToken("Bot", svc.ID, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	reqTok := httptest.NewRequest(http.MethodGet, "/p/app/via-token", nil)
	reqTok.Header.Set("Authorization", "Bearer "+rawToken)
	rrTok := httptest.NewRecorder()
	h.ServeHTTP(rrTok, reqTok)
	if rrTok.Code != http.StatusOK || gotPath != "/via-token" {
		t.Fatalf("token proxy = %d path=%q", rrTok.Code, gotPath)
	}

	// 5. Root path /hook/cb forwards publicly.
	reqHook := httptest.NewRequest(http.MethodGet, "/hook/cb", nil)
	rrHook := httptest.NewRecorder()
	h.ServeHTTP(rrHook, reqHook)
	if rrHook.Code != http.StatusOK || gotPath != "/hook/cb" {
		t.Fatalf("root path proxy = %d path=%q", rrHook.Code, gotPath)
	}

	// 6. Health prober marks live backend as "up".
	states := srv.health.ProbeAll(context.Background(), []domain.Service{svc, pubSvc})
	if states[svc.ID].Status != "up" || states[pubSvc.ID].Status != "up" {
		t.Fatalf("expected live backends up, got %+v", states)
	}
}
