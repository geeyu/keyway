package router

import (
	"testing"

	"github.com/geeyu/keyway/internal/domain"
)

func TestRouterMatchingLongestPrefix(t *testing.T) {
	r := New()
	snap := r.Replace(nil, domain.Settings{DefaultServiceID: "web"}, []domain.Service{
		{ID: "api", Path: "/api-tool", RootPaths: []string{"/hook"}},
		{ID: "api-v2", Path: "/api-tool/v2", RootPaths: []string{"/hook/special"}},
		{ID: "web", Path: "/web"},
	}, 1)

	m := snap.MatchProxyPath("/p/api-tool/v2/items")
	if m == nil || m.Service.ID != "api-v2" || m.RemainingPath != "/items" || m.Prefix != "/p/api-tool/v2" {
		t.Fatalf("unexpected match: %+v", m)
	}

	// Segment boundary: /p/web2 must NOT match /p/web.
	if m := snap.MatchProxyPath("/p/web2/foo"); m != nil {
		t.Fatalf("unexpected boundary match: %+v", m)
	}

	// RootPath longest prefix match.
	rm := snap.MatchRootPath("/hook/special/cb")
	if rm == nil || rm.Service.ID != "api-v2" || !rm.ViaRootPath || rm.RemainingPath != "/hook/special/cb" {
		t.Fatalf("unexpected root match: %+v", rm)
	}
	if rm := snap.MatchRootPath("/hooked"); rm != nil {
		t.Fatalf("/hooked must not match /hook: %+v", rm)
	}

	// Bare service shortcut.
	svc, rest := snap.MatchBareService("/web/dash")
	if svc == nil || svc.ID != "web" || rest != "/dash" {
		t.Fatalf("unexpected bare match: svc=%+v rest=%q", svc, rest)
	}
	if snap.DefaultService() == nil || snap.DefaultService().ID != "web" {
		t.Fatal("default service not resolved")
	}
}
