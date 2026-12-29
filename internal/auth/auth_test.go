package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSessionAndPendingPurposeIsolation(t *testing.T) {
	a := New("super-secret-key", 3600, "")

	// Session bound to version 1 fails after version increments to 2.
	sessCookie := a.SetSessionCookie(1, true)
	pair := strings.SplitN(sessCookie, ";", 2)[0]
	if !a.ValidateSession(pair, 1).Valid {
		t.Fatal("expected valid session for version 1")
	}
	if a.ValidateSession(pair, 2).Valid {
		t.Fatal("session version 1 must be invalid when expected version is 2")
	}

	// Pending token for 2fa_verify must NEVER satisfy 2fa_enroll (blocks 2FA overwrite bypass!).
	pendCookie := a.SetPendingCookie(Purpose2FAVerify, 1, 300, false)
	pendPair := strings.SplitN(pendCookie, ";", 2)[0]
	if !a.ValidatePending(pendPair, Purpose2FAVerify, 1) {
		t.Fatal("expected pending verify token to validate for Purpose2FAVerify")
	}
	if a.ValidatePending(pendPair, Purpose2FAEnroll, 1) {
		t.Fatal("CRITICAL: 2fa_verify pending token accepted as 2fa_enroll!")
	}
	if a.ValidatePending(pendPair, Purpose2FAVerify, 2) {
		t.Fatal("pending token must be invalidated by session_version bump")
	}

	// Setup token bound to purpose and version.
	setupCookie := a.SetSetupCookie(Purpose2FAEnroll, "MYSECRET", 1, 300, false)
	setupPair := strings.SplitN(setupCookie, ";", 2)[0]
	if sec, ok := a.ValidateSetup(setupPair, Purpose2FAEnroll, 1); !ok || sec != "MYSECRET" {
		t.Fatalf("expected setup secret, got %q ok=%v", sec, ok)
	}
	if _, ok := a.ValidateSetup(setupPair, PurposeFirstSetup, 1); ok {
		t.Fatal("setup token with wrong purpose must fail")
	}
}

func TestTOTPAntiReplay(t *testing.T) {
	a := New("sec", 3600, "")
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000010, 0)
	code, err := GenerateTOTPCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !a.VerifyTOTP(secret, code, now) {
		t.Fatal("first TOTP verification should succeed")
	}
	if a.VerifyTOTP(secret, code, now) {
		t.Fatal("replaying the exact same TOTP code must be rejected")
	}
	// Next 30s window must succeed.
	nextTime := now.Add(30 * time.Second)
	nextCode, _ := GenerateTOTPCode(secret, nextTime)
	if !a.VerifyTOTP(secret, nextCode, nextTime) {
		t.Fatal("next time-step TOTP should succeed")
	}
}

func TestStripGatewayCookiesRemovesAllSecrets(t *testing.T) {
	in := "app_sid=abc; kw_session=s1; kw_pending=p1; kw_setup=t1; kw_route=/p/a; kw_route_12345678=/p/b; theme=dark"
	got := StripGatewayCookies(in)
	if got != "app_sid=abc; theme=dark" {
		t.Fatalf("StripGatewayCookies = %q, want %q", got, "app_sid=abc; theme=dark")
	}
}

func TestTrustedProxyAndClientIP(t *testing.T) {
	a := New("sec", 3600, "127.0.0.1/32")

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:43210"
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 127.0.0.1")
	req.Header.Set("X-Forwarded-Proto", "https")
	if ip := a.ClientIP(req); ip != "203.0.113.9" {
		t.Fatalf("trusted proxy client IP = %q", ip)
	}
	if !a.IsSecureRequest(req, "") {
		t.Fatal("expected secure request from trusted proxy")
	}

	// Untrusted peer spoofing XFF must be ignored.
	spoof := httptest.NewRequest(http.MethodGet, "/", nil)
	spoof.RemoteAddr = "198.51.100.7:5555"
	spoof.Header.Set("X-Forwarded-For", "1.2.3.4")
	spoof.Header.Set("X-Forwarded-Proto", "https")
	if ip := a.ClientIP(spoof); ip != "198.51.100.7" {
		t.Fatalf("untrusted peer IP = %q", ip)
	}
	if a.IsSecureRequest(spoof, "") {
		t.Fatal("spoofed X-Forwarded-Proto from untrusted peer must not mark secure")
	}

	// Spoofed leftmost XFF behind a trusted proxy appending real client IP must return the rightmost untrusted IP.
	xffSpoof := httptest.NewRequest(http.MethodGet, "/", nil)
	xffSpoof.RemoteAddr = "127.0.0.1:43211"
	xffSpoof.Header.Set("X-Forwarded-For", "127.0.0.1, 1.1.1.1, 198.51.100.42")
	if ip := a.ClientIP(xffSpoof); ip != "198.51.100.42" {
		t.Fatalf("rightmost untrusted XFF client IP = %q, want 198.51.100.42", ip)
	}
}
