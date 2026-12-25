package health

import (
	"context"
	"testing"

	"github.com/geeyu/keyway/internal/domain"
	"github.com/geeyu/keyway/internal/proxy"
)

func TestProberRejectsPublicHostAndPrunes(t *testing.T) {
	p := NewProber(proxy.NewSafeDialer(0))
	st := p.ProbeAll(context.Background(), []domain.Service{
		{ID: "pub", Host: "8.8.8.8", Port: 53},
	})
	if st["pub"].Status != "down" {
		t.Fatalf("public host should be down/rejected, got %+v", st["pub"])
	}
	st = p.ProbeAll(context.Background(), nil)
	if len(st) != 0 {
		t.Fatalf("expected pruned empty map, got %+v", st)
	}
}
