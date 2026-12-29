package domain

import (
	"errors"
	"net"
	"strings"
	"testing"
)

func TestIsPrivateIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"10.0.0.5", true},
		{"172.16.1.2", true},
		{"192.168.1.10", true},
		{"100.64.0.5", true},       // CGNAT / Tailscale
		{"fd00::1", true},          // IPv6 ULA
		{"169.254.169.254", false}, // AWS/GCP IMDS link-local
		{"fe80::1", false},         // IPv6 link-local
		{"8.8.8.8", false},         // public
		{"1.1.1.1", false},
		{"0.0.0.0", false},
	}
	for _, tc := range cases {
		got := IsPrivateIP(net.ParseIP(tc.ip))
		if got != tc.want {
			t.Errorf("IsPrivateIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
}

func TestValidateRootPathsRejectsTraversalAndReserved(t *testing.T) {
	bad := [][]string{
		{"/"},
		{"//evil"},
		{"relative"},
		{"/a/../b"},
		{"/.."},
		{"/."},
		{"/_"},
		{"/_/api/foo"},
		{"/p/app"},
		{"/s/token"},
		{"/_/assets"},
		{"/.well-known/acme"},
		{"/ws", "/ws"},
	}
	for _, in := range bad {
		if _, err := ValidateRootPaths(in); err == nil {
			t.Errorf("ValidateRootPaths(%v) should fail", in)
		}
	}
	got, err := ValidateRootPaths([]string{"/webhook/", " /health "})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(got) != 2 || got[0] != "/webhook" || got[1] != "/health" {
		t.Fatalf("got %v", got)
	}
}

func TestPrepareNewServiceAndPatchValidation(t *testing.T) {
	s1, err := PrepareNewService(nil, Service{
		Name:      "Jupyter Lab",
		Port:      8888,
		RootPaths: []string{"/hook"},
	}, nil)
	if err != nil {
		t.Fatalf("prepare s1: %v", err)
	}
	if s1.ID != "jupyter-lab" || s1.Path != "/jupyter-lab" || s1.Host != "127.0.0.1" || s1.Scheme != "http" {
		t.Fatalf("unexpected s1: %+v", s1)
	}

	// Duplicate root path on create must be rejected globally.
	_, err = PrepareNewService([]Service{s1}, Service{
		Name:      "Another",
		Port:      8889,
		RootPaths: []string{"/hook"},
	}, nil)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate root path, got %v", err)
	}

	// Non-ASCII names get unique IDs & paths.
	s2, err := PrepareNewService([]Service{s1}, Service{Name: "测试服务", Port: 9000}, nil)
	if err != nil {
		t.Fatalf("prepare s2: %v", err)
	}
	s3, err := PrepareNewService([]Service{s1, s2}, Service{Name: "另一个测试", Port: 9001}, nil)
	if err != nil {
		t.Fatalf("prepare s3: %v", err)
	}
	if s2.ID != "service" || s3.ID != "service-2" || s3.Path != "/service-2" {
		t.Fatalf("unexpected chinese slugs: s2=%+v s3=%+v", s2, s3)
	}

	// Oversized name rejected in domain layer.
	_, err = PrepareNewService(nil, Service{Name: strings.Repeat("a", MaxNameLen+1), Port: 8080}, nil)
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for long name, got %v", err)
	}

	// Patch enforces self-loop check and path uniqueness.
	newPort := 1314
	_, err = ApplyServicePatch([]Service{s1}, s1.ID, ServicePatch{Port: &newPort}, func(host string, port int) error {
		if port == 1314 {
			return ErrSelfLoop
		}
		return nil
	})
	if !errors.Is(err, ErrSelfLoop) {
		t.Fatalf("expected ErrSelfLoop, got %v", err)
	}
}

func TestValidatePublicOrigin(t *testing.T) {
	got, err := ValidatePublicOrigin("https://GW.Example.COM/")
	if err != nil || got != "https://gw.example.com" {
		t.Fatalf("got %q err %v", got, err)
	}
	for _, bad := range []string{"ftp://a.com", "https://a.com/path", "https://u:p@a.com", "gw.example.com"} {
		if _, err := ValidatePublicOrigin(bad); err == nil {
			t.Errorf("ValidatePublicOrigin(%q) should fail", bad)
		}
	}
}

func TestServiceAuthorizeMatrix(t *testing.T) {
	cases := []struct {
		name      string
		mode      AccessMode
		wsEnabled bool
		authed    bool
		directLAN bool
		isWS      bool
		want      AccessDecision
	}{
		{"private anon http", AccessPrivate, true, false, false, false, AccessRequireAuth},
		{"private lan anon http", AccessPrivate, true, false, true, false, AccessRequireAuth},
		{"private anon ws disabled hides ws state", AccessPrivate, false, false, false, true, AccessRequireAuth},
		{"private authed ws disabled", AccessPrivate, false, true, false, true, AccessForbiddenWS},
		{"private authed ws enabled", AccessPrivate, true, true, false, true, AccessAllow},
		{"lan direct anon http", AccessLAN, true, false, true, false, AccessAllow},
		{"lan direct anon ws", AccessLAN, true, false, true, true, AccessAllow},
		{"lan public anon http", AccessLAN, true, false, false, false, AccessRequireAuth},
		{"lan public authed http", AccessLAN, true, true, false, false, AccessAllow},
		{"lan_only public authed forbidden", AccessLANOnly, true, true, false, false, AccessForbiddenLAN},
		{"lan_only direct anon allow", AccessLANOnly, true, false, true, false, AccessAllow},
		{"public public anon http allow", AccessPublic, true, false, false, false, AccessAllow},
		{"public public anon ws denied", AccessPublic, true, false, false, true, AccessRequireAuth},
		{"public direct anon ws allow", AccessPublic, true, false, true, true, AccessAllow},
		{"public public authed ws allow", AccessPublic, true, true, false, true, AccessAllow},
	}
	for _, tc := range cases {
		svc := Service{AccessMode: tc.mode, WebSocket: tc.wsEnabled}
		if got := svc.Authorize(tc.authed, tc.directLAN, tc.isWS); got != tc.want {
			t.Errorf("%s: Authorize(%v,%v,%v) = %v, want %v", tc.name, tc.authed, tc.directLAN, tc.isWS, got, tc.want)
		}
	}
}

func TestValidatePasswordAndTokenExpireDays(t *testing.T) {
	if err := ValidatePassword("short"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("short password should fail: %v", err)
	}
	if err := ValidatePassword(strings.Repeat("a", MaxPasswordBytes+1)); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("oversized password (>72 bytes) should fail: %v", err)
	}
	if err := ValidatePassword("ValidPass!2026"); err != nil {
		t.Fatalf("valid password failed: %v", err)
	}
	if err := ValidateTokenExpireDays(-1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("negative expire_days should fail: %v", err)
	}
	if err := ValidateTokenExpireDays(MaxTokenExpireDays + 1); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("excessive expire_days should fail: %v", err)
	}
	if err := ValidateTokenExpireDays(90); err != nil {
		t.Fatalf("valid expire_days failed: %v", err)
	}
	if err := ValidateHostSyntax("8.8.8.8"); !errors.Is(err, ErrDisallowedHost) {
		t.Fatalf("public literal IP should fail ValidateHostSyntax: %v", err)
	}
	if err := ValidateHostSyntax("127.0.0.1"); err != nil {
		t.Fatalf("loopback should pass ValidateHostSyntax: %v", err)
	}
}

func TestValidateTrustedProxyMultiCIDRAndStaticSwitch(t *testing.T) {
	got, err := ValidateTrustedProxy("127.0.0.1/32, ::1, 127.0.0.1")
	if err != nil || got != "127.0.0.1/32,::1/128" {
		t.Fatalf("ValidateTrustedProxy multi = %q err=%v", got, err)
	}
	if !IsTrustedProxyTooBroad("127.0.0.1/32,0.0.0.0/0") {
		t.Fatal("expected 0.0.0.0/0 in list to be flagged too broad")
	}
	if IsTrustedProxyTooBroad("127.0.0.1/32,::1/128") {
		t.Fatal("narrow loopback CIDRs must not be flagged too broad")
	}

	staticSvc, err := PrepareNewService(nil, Service{
		Name:        "Static Docs",
		Scheme:      SchemeStatic,
		BackendPath: "/var/www/docs",
	}, nil)
	if err != nil {
		t.Fatalf("prepare static: %v", err)
	}
	// Attempting to enable WebSocket on a static service must remain false.
	wsTrue := true
	patchedStatic, err := ApplyServicePatch([]Service{staticSvc}, staticSvc.ID, ServicePatch{WebSocket: &wsTrue}, nil)
	if err != nil || patchedStatic.WebSocket {
		t.Fatalf("static service must keep WebSocket=false, got ws=%v err=%v", patchedStatic.WebSocket, err)
	}
	// Switching static -> http without a valid port must be rejected (no port=0 persisted).
	httpScheme := "http"
	host := "127.0.0.1"
	if _, err := ApplyServicePatch([]Service{staticSvc}, staticSvc.ID, ServicePatch{Scheme: &httpScheme, Host: &host}, nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput when switching static -> http without port, got %v", err)
	}
}
