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
