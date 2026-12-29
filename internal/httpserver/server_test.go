package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/geeyu/keyway/internal/auth"
	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/storage"
)

func newTestServer(t *testing.T, withOwner bool) (*Server, *storage.Store, string) {
	t.Helper()
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	totpSecret := ""
	if withOwner {
		hash, err := auth.HashPassword("password123")
		if err != nil {
			t.Fatal(err)
		}
		totpSecret, err = auth.GenerateTOTPSecret()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.InitOwner("geeyu", hash, totpSecret); err != nil {
			t.Fatal(err)
		}
	}

	srv, err := New(st, Options{ListenPort: 1314, Version: "test"})
	if err != nil {
		t.Fatalf("httpserver.New: %v", err)
	}
	t.Cleanup(srv.Close)
	return srv, st, totpSecret
}

func cookieHeaderFrom(res *http.Response) string {
	var parts []string
	for _, c := range res.Cookies() {
		if c.MaxAge < 0 || c.Value == "" {
			continue
		}
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

func loginSessionCookie(t *testing.T, srv *Server, totpSecret string) string {
	t.Helper()
	h := srv.Handler()

	// Step 1: password
	form := url.Values{"username": {"geeyu"}, "password": {"password123"}}
	req := httptest.NewRequest(http.MethodPost, "/_/auth/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusFound || !strings.HasPrefix(rr.Header().Get("Location"), "/_/auth/2fa") {
		t.Fatalf("login step 1 = %d loc=%q", rr.Code, rr.Header().Get("Location"))
	}
	pendCookie := cookieHeaderFrom(rr.Result())

	// Step 2: TOTP
	code, err := auth.GenerateTOTPCode(totpSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	form2 := url.Values{"code": {code}}
	req2 := httptest.NewRequest(http.MethodPost, "/_/auth/2fa", strings.NewReader(form2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.Header.Set("Cookie", pendCookie)
	req2.Header.Set("Origin", "http://example.com")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if rr2.Code != http.StatusFound || rr2.Header().Get("Location") != "/_/" {
		t.Fatalf("login step 2 = %d loc=%q body=%s", rr2.Code, rr2.Header().Get("Location"), rr2.Body.String())
	}
	sess := cookieHeaderFrom(rr2.Result())
	if !strings.Contains(sess, auth.SessionCookieName+"=") {
		t.Fatalf("missing session cookie: %q", sess)
	}
	return sess
}

func TestFirstRunSetupAndLockout(t *testing.T) {
	srv, st, _ := newTestServer(t, false)
	h := srv.Handler()

	// Uninitialized "/" redirects to /setup.
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	if rr.Code != http.StatusFound || rr.Header().Get("Location") != "/_/auth/setup" {
		t.Fatalf("uninitialized / = %d loc=%q", rr.Code, rr.Header().Get("Location"))
	}

	// GET /setup issues kw_setup cookie and renders secret.
	rrSetup := httptest.NewRecorder()
	h.ServeHTTP(rrSetup, httptest.NewRequest(http.MethodGet, "/_/auth/setup", nil))
	if rrSetup.Code != http.StatusOK {
		t.Fatalf("GET /setup = %d", rrSetup.Code)
	}
	setupCookie := cookieHeaderFrom(rrSetup.Result())

	// GET /2fa/qr MUST succeed with setup cookie during first-run setup!
	reqQR := httptest.NewRequest(http.MethodGet, "/_/auth/2fa/qr", nil)
	reqQR.Header.Set("Cookie", setupCookie)
	rrQR := httptest.NewRecorder()
	h.ServeHTTP(rrQR, reqQR)
	if rrQR.Code != http.StatusOK || rrQR.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET /2fa/qr during setup = %d ct=%q", rrQR.Code, rrQR.Header().Get("Content-Type"))
	}

	// Extract secret from setup cookie via authenticator helper.
	secret, ok := srv.auth.ValidateSetup(setupCookie, auth.PurposeFirstSetup, 0)
	if !ok {
		t.Fatal("failed to extract setup secret")
	}
	code, _ := auth.GenerateTOTPCode(secret, time.Now())

	// Complete setup.
	form := url.Values{
		"username":         {"geeyu"},
		"password":         {"strongpass123"},
		"confirm_password": {"strongpass123"},
		"code":             {code},
	}
	reqPost := httptest.NewRequest(http.MethodPost, "/_/auth/setup", strings.NewReader(form.Encode()))
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqPost.Header.Set("Cookie", setupCookie)
	reqPost.Header.Set("Origin", "http://example.com")
	rrPost := httptest.NewRecorder()
	h.ServeHTTP(rrPost, reqPost)
	if rrPost.Code != http.StatusFound || rrPost.Header().Get("Location") != "/_/" {
		t.Fatalf("POST /_/auth/setup = %d loc=%q", rrPost.Code, rrPost.Header().Get("Location"))
	}
	if !strings.Contains(cookieHeaderFrom(rrPost.Result()), auth.SessionCookieName+"=") {
		t.Fatal("setup did not issue session cookie")
	}

	// After init, /setup must redirect to /login and refuse re-setup.
	rrAgain := httptest.NewRecorder()
	h.ServeHTTP(rrAgain, httptest.NewRequest(http.MethodGet, "/_/auth/setup", nil))
	if rrAgain.Code != http.StatusFound || rrAgain.Header().Get("Location") != "/_/auth/login" {
		t.Fatalf("post-init /setup = %d loc=%q", rrAgain.Code, rrAgain.Header().Get("Location"))
	}

	owner, _ := st.GetOwner()
	if owner == nil || owner.Username != "geeyu" || !owner.Has2FA() {
		t.Fatalf("unexpected owner after setup: %+v", owner)
	}
}

// Security regression: an attacker with ONLY the password of a 2FA-enrolled account
// must NEVER be able to visit /2fa/setup with the pending 2fa_verify cookie to overwrite TOTP.
func TestCannotBypassEnrolled2FAViaSetupEndpoint(t *testing.T) {
	srv, st, origSecret := newTestServer(t, true)
	h := srv.Handler()

	// Step 1: attacker knows password and receives kw_pending (Purpose2FAVerify).
	form := url.Values{"username": {"geeyu"}, "password": {"password123"}}
	req := httptest.NewRequest(http.MethodPost, "/_/auth/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	pendCookie := cookieHeaderFrom(rr.Result())

	// Attacker tries to jump to GET /2fa/setup.
	reqBypass := httptest.NewRequest(http.MethodGet, "/_/auth/2fa/setup", nil)
	reqBypass.Header.Set("Cookie", pendCookie)
	rrBypass := httptest.NewRecorder()
	h.ServeHTTP(rrBypass, reqBypass)
	if rrBypass.Code != http.StatusFound || rrBypass.Header().Get("Location") != "/_/auth/login" {
		t.Fatalf("CRITICAL: enrolled user pending token accessed /2fa/setup: status=%d loc=%q", rrBypass.Code, rrBypass.Header().Get("Location"))
	}

	// Attacker tries to load /2fa/qr.
	reqQR := httptest.NewRequest(http.MethodGet, "/_/auth/2fa/qr", nil)
	reqQR.Header.Set("Cookie", pendCookie)
	rrQR := httptest.NewRecorder()
	h.ServeHTTP(rrQR, reqQR)
	if rrQR.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /2fa/qr with verify cookie, got %d", rrQR.Code)
	}

	// Owner's original TOTP secret must remain untouched.
	owner, _ := st.GetOwner()
	if owner.TOTPSecret != origSecret {
		t.Fatal("owner TOTP secret was modified!")
	}
}

// After CLI 2fa-reset, password login issues Purpose2FAEnroll -> /2fa/setup and /2fa/qr
// BOTH work, and completing enrollment preserves `next` redirect!
func TestForced2FAEnrollmentAfterCLIResetAndQRWorks(t *testing.T) {
	srv, st, _ := newTestServer(t, true)
	h := srv.Handler()

	if _, err := st.UpdateOwnerTOTP("", true); err != nil {
		t.Fatal(err)
	}
	if err := srv.Reload(); err != nil {
		t.Fatal(err)
	}

	form := url.Values{"username": {"geeyu"}, "password": {"password123"}, "next": {"/p/jupyter/"}}
	req := httptest.NewRequest(http.MethodPost, "/_/auth/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://example.com")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusFound || !strings.HasPrefix(rr.Header().Get("Location"), "/_/auth/2fa/setup?next=") {
		t.Fatalf("expected redirect to /2fa/setup?next=..., got %d %q", rr.Code, rr.Header().Get("Location"))
	}
	pendCookie := cookieHeaderFrom(rr.Result())

	// GET /2fa/setup returns 200 and sets kw_setup.
	reqGet := httptest.NewRequest(http.MethodGet, "/_/auth/2fa/setup?next=/p/jupyter/", nil)
	reqGet.Header.Set("Cookie", pendCookie)
	rrGet := httptest.NewRecorder()
	h.ServeHTTP(rrGet, reqGet)
	if rrGet.Code != http.StatusOK {
		t.Fatalf("GET /2fa/setup = %d", rrGet.Code)
	}
	bothCookies := pendCookie + "; " + cookieHeaderFrom(rrGet.Result())

	// GET /2fa/qr MUST return 200 image/png during forced enrollment!
	reqQR := httptest.NewRequest(http.MethodGet, "/_/auth/2fa/qr", nil)
	reqQR.Header.Set("Cookie", bothCookies)
	rrQR := httptest.NewRecorder()
	h.ServeHTTP(rrQR, reqQR)
	if rrQR.Code != http.StatusOK || rrQR.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("forced enrollment /2fa/qr = %d ct=%q", rrQR.Code, rrQR.Header().Get("Content-Type"))
	}

	// Complete enrollment and verify redirect back to /p/jupyter/.
	owner, _ := st.GetOwner()
	secret, ok := srv.auth.ValidateSetup(bothCookies, auth.Purpose2FAEnroll, owner.SessionVersion)
	if !ok {
		t.Fatal("missing setup secret")
	}
	code, _ := auth.GenerateTOTPCode(secret, time.Now())
	postForm := url.Values{"code": {code}, "next": {"/p/jupyter/"}}
	reqPost := httptest.NewRequest(http.MethodPost, "/_/auth/2fa/setup", strings.NewReader(postForm.Encode()))
	reqPost.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqPost.Header.Set("Cookie", bothCookies)
	reqPost.Header.Set("Origin", "http://example.com")
	rrPost := httptest.NewRecorder()
	h.ServeHTTP(rrPost, reqPost)
	if rrPost.Code != http.StatusFound || rrPost.Header().Get("Location") != "/p/jupyter/" {
		t.Fatalf("post enroll = %d loc=%q", rrPost.Code, rrPost.Header().Get("Location"))
	}
}

func TestWebSocketAuthInvariantAndScopedTokens(t *testing.T) {
	srv, st, _ := newTestServer(t, true)
	h := srv.Handler()

	svc, err := st.AddService(domain.Service{
		Name:      "Public Demo",
		Host:      "127.0.0.1",
		Port:      19999,
		Path:      "/demo",
		WebSocket: true,
		NoAuth:    true,
		RootPaths: []string{"/ws"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = srv.Reload()

	// 1. Anonymous WebSocket on no_auth /p/demo/ MUST be rejected (401)!
	wsReq := httptest.NewRequest(http.MethodGet, "/p/demo/socket", nil)
	wsReq.Header.Set("Connection", "Upgrade")
	wsReq.Header.Set("Upgrade", "websocket")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, wsReq)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous WS on no_auth /p/demo = %d, want 401", rr.Code)
	}

	// 2. Anonymous WebSocket on root_paths /ws MUST be rejected (401)!
	wsRoot := httptest.NewRequest(http.MethodGet, "/ws", nil)
	wsRoot.Header.Set("Connection", "Upgrade")
	wsRoot.Header.Set("Upgrade", "websocket")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, wsRoot)
	if rr2.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous WS on root_paths /ws = %d, want 401", rr2.Code)
	}

	// 3. Scoped Access Token MUST NEVER grant access to /api/services (control plane).
	_, rawToken, err := st.CreateToken("WS Client", svc.ID, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	apiReq := httptest.NewRequest(http.MethodGet, "/_/api/services", nil)
	apiReq.Header.Set("Authorization", "Bearer "+rawToken)
	rrAPI := httptest.NewRecorder()
	h.ServeHTTP(rrAPI, apiReq)
	if rrAPI.Code != http.StatusUnauthorized {
		t.Fatalf("scoped proxy token accessed control API: status=%d, want 401", rrAPI.Code)
	}

	// 4. Token with allow_ws=false must still be rejected for WS upgrade.
	_, httpOnlyToken, err := st.CreateToken("HTTP Only", svc.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	wsDenied := httptest.NewRequest(http.MethodGet, "/ws?token="+httpOnlyToken, nil)
	wsDenied.Header.Set("Connection", "Upgrade")
	wsDenied.Header.Set("Upgrade", "websocket")
	rrDenied := httptest.NewRecorder()
	h.ServeHTTP(rrDenied, wsDenied)
	if rrDenied.Code != http.StatusUnauthorized {
		t.Fatalf("HTTP-only token allowed WS: status=%d, want 401", rrDenied.Code)
	}
}

func TestAPIServicesAuditSettingsAndCSRF(t *testing.T) {
	srv, _, secret := newTestServer(t, true)
	h := srv.Handler()
	sess := loginSessionCookie(t, srv, secret)

	// Cross-origin POST rejected with 403.
	csrfReq := httptest.NewRequest(http.MethodPost, "/_/api/services", strings.NewReader(`{"name":"X","port":8080}`))
	csrfReq.Header.Set("Cookie", sess)
	csrfReq.Header.Set("Origin", "https://evil.example")
	rrCSRF := httptest.NewRecorder()
	h.ServeHTTP(rrCSRF, csrfReq)
	if rrCSRF.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST = %d, want 403", rrCSRF.Code)
	}

	// GET /logout rejected (prevents logout CSRF).
	rrLogoutGet := httptest.NewRecorder()
	h.ServeHTTP(rrLogoutGet, httptest.NewRequest(http.MethodGet, "/_/auth/logout", nil))
	if rrLogoutGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /logout = %d, want 405", rrLogoutGet.Code)
	}

	// Create service via API.
	addReq := httptest.NewRequest(http.MethodPost, "/_/api/services", strings.NewReader(`{"name":"Jupyter","port":8888,"category":"Dev"}`))
	addReq.Header.Set("Cookie", sess)
	addReq.Header.Set("Origin", "http://example.com")
	rrAdd := httptest.NewRecorder()
	h.ServeHTTP(rrAdd, addReq)
	if rrAdd.Code != http.StatusCreated {
		t.Fatalf("POST /api/services = %d body=%s", rrAdd.Code, rrAdd.Body.String())
	}

	// Query SQLite audit log via API — should contain login + service_added.
	auditReq := httptest.NewRequest(http.MethodGet, "/_/api/audit?action=service_added", nil)
	auditReq.Header.Set("Cookie", sess)
	rrAudit := httptest.NewRecorder()
	h.ServeHTTP(rrAudit, auditReq)
	if rrAudit.Code != http.StatusOK {
		t.Fatalf("GET /api/audit = %d", rrAudit.Code)
	}
	var auditResp struct {
		Total  int                 `json:"total"`
		Events []domain.AuditEvent `json:"events"`
	}
	if err := json.Unmarshal(rrAudit.Body.Bytes(), &auditResp); err != nil {
		t.Fatal(err)
	}
	if auditResp.Total != 1 || len(auditResp.Events) != 1 || auditResp.Events[0].Target != "jupyter" {
		t.Fatalf("unexpected audit response: %+v", auditResp)
	}

	// Password change revokes old session cookie.
	pwReq := httptest.NewRequest(http.MethodPut, "/_/api/account/password",
		strings.NewReader(`{"current_password":"password123","new_password":"newpassword456"}`))
	pwReq.Header.Set("Cookie", sess)
	pwReq.Header.Set("Origin", "http://example.com")
	rrPW := httptest.NewRecorder()
	h.ServeHTTP(rrPW, pwReq)
	if rrPW.Code != http.StatusOK {
		t.Fatalf("PUT /api/account/password = %d body=%s", rrPW.Code, rrPW.Body.String())
	}

	// Old session must now return 401.
	staleReq := httptest.NewRequest(http.MethodGet, "/_/api/services", nil)
	staleReq.Header.Set("Cookie", sess)
	rrStale := httptest.NewRecorder()
	h.ServeHTTP(rrStale, staleReq)
	if rrStale.Code != http.StatusUnauthorized {
		t.Fatalf("stale session after password change = %d, want 401", rrStale.Code)
	}
}
