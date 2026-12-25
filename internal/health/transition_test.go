package health

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
)

func TestProberOnTransitionOnlyFiresOnRealChanges(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	u, _ := url.Parse(srv.URL)
	host, portStr, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(portStr)

	p := NewProber(proxy.NewSafeDialer(0))
	var (
		mu          sync.Mutex
		transitions []Transition
	)
	p.SetOnTransition(func(tr Transition) {
		mu.Lock()
		transitions = append(transitions, tr)
		mu.Unlock()
	})

	svc := domain.Service{ID: "svc-1", Name: "Demo", Scheme: "http", Host: host, Port: port, Path: "/demo"}
	ctx := context.Background()

	// 1. Initial probe (unknown -> up) must NOT emit a transition alert.
	p.ProbeAll(ctx, []domain.Service{svc})
	mu.Lock()
	if len(transitions) != 0 {
		t.Fatalf("initial probe emitted transition: %+v", transitions)
	}
	mu.Unlock()

	// 2. Stop backend -> up -> down MUST emit one transition.
	srv.Close()
	p.ProbeAll(ctx, []domain.Service{svc})
	mu.Lock()
	if len(transitions) != 1 || transitions[0].From != "up" || transitions[0].To != "down" || transitions[0].ServicePath != "/demo" {
		t.Fatalf("expected up->down transition, got %+v", transitions)
	}
	mu.Unlock()

	// 3. Repeated down -> down must NOT emit duplicate alert.
	p.ProbeAll(ctx, []domain.Service{svc})
	mu.Lock()
	if len(transitions) != 1 {
		t.Fatalf("repeated down probe emitted extra transition: %+v", transitions)
	}
	mu.Unlock()
}
