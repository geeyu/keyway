package stats

import (
	"testing"
	"time"
)

func TestCollectorSeparatesHTTPAndWebSocketAndPrunes(t *testing.T) {
	c := New()
	sc := c.ServiceFor("jupyter", "Jupyter", "/jupyter")

	doneHTTP := c.Begin(sc, false)
	time.Sleep(2 * time.Millisecond)
	doneHTTP(100, 500, false)

	doneWS := c.Begin(sc, true)
	snap := c.Snapshot()
	if snap.ActiveWS != 1 || snap.ActiveRequests != 0 {
		t.Fatalf("unexpected active counts: http=%d ws=%d", snap.ActiveRequests, snap.ActiveWS)
	}
	doneWS(0, 0, false)

	snap = c.Snapshot()
	if snap.Requests != 2 || snap.BytesIn != 100 || snap.BytesOut != 500 || snap.ActiveWS != 0 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
	if len(snap.Services) != 1 || snap.Services[0].AvgMillis <= 0 {
		t.Fatalf("expected positive http avg_ms, got %+v", snap.Services)
	}

	c.PruneServices(map[string]bool{})
	if len(c.Snapshot().Services) != 0 {
		t.Fatal("expected deleted service pruned")
	}
}
