package stats

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// ServiceCounters holds atomic runtime metrics for one service.
// Short-lived HTTP latencies are tracked separately from WebSocket tunnels so
// multi-hour WebSocket connections never distort avg_ms.
type ServiceCounters struct {
	Requests   atomic.Int64
	Errors     atomic.Int64
	BytesIn    atomic.Int64
	BytesOut   atomic.Int64
	ActiveHTTP atomic.Int64
	ActiveWS   atomic.Int64
	TotalWS    atomic.Int64
	HTTPCount  atomic.Int64
	HTTPNanos  atomic.Int64
}

// ServiceSnapshot is the JSON-ready point-in-time counter view for one service.
type ServiceSnapshot struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Path       string  `json:"path"`
	Requests   int64   `json:"requests"`
	Errors     int64   `json:"errors"`
	BytesIn    int64   `json:"bytes_in"`
	BytesOut   int64   `json:"bytes_out"`
	ActiveHTTP int64   `json:"active_http"`
	ActiveWS   int64   `json:"active_ws"`
	AvgMillis  float64 `json:"avg_ms"`
}

// Snapshot is the gateway-wide runtime metrics view.
type Snapshot struct {
	StartedAt      time.Time         `json:"started_at"`
	UptimeSeconds  int64             `json:"uptime_seconds"`
	Requests       int64             `json:"requests"`
	Errors         int64             `json:"errors"`
	ActiveRequests int64             `json:"active_requests"`
	ActiveWS       int64             `json:"active_ws"`
	BytesIn        int64             `json:"bytes_in"`
	BytesOut       int64             `json:"bytes_out"`
	AvgMillis      float64           `json:"avg_ms"`
	Services       []ServiceSnapshot `json:"services"`
}

type serviceLabel struct {
	Name string
	Path string
}

// Collector aggregates gateway and per-service metrics.
type Collector struct {
	startedAt time.Time

	requests   atomic.Int64
	errors     atomic.Int64
	activeHTTP atomic.Int64
	activeWS   atomic.Int64
	bytesIn    atomic.Int64
	bytesOut   atomic.Int64
	httpCount  atomic.Int64
	httpNanos  atomic.Int64

	mu       sync.RWMutex
	services map[string]*ServiceCounters
	labels   map[string]serviceLabel
}

// New creates a Collector starting uptime now.
func New() *Collector {
	return &Collector{
		startedAt: time.Now().UTC(),
		services:  make(map[string]*ServiceCounters),
		labels:    make(map[string]serviceLabel),
	}
}

// ServiceFor returns (creating if needed) the counters for service id.
func (c *Collector) ServiceFor(id, name, path string) *ServiceCounters {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	sc := c.services[id]
	lbl := c.labels[id]
	c.mu.RUnlock()
	if sc != nil && lbl.Name == name && lbl.Path == path {
		return sc
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if sc = c.services[id]; sc == nil {
		sc = &ServiceCounters{}
		c.services[id] = sc
	}
	c.labels[id] = serviceLabel{Name: name, Path: path}
	return sc
}

// PruneServices drops counter maps for services that no longer exist while
// preserving the aggregate "__shares__" bucket across reloads.
func (c *Collector) PruneServices(activeIDs map[string]bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for id := range c.services {
		if id == "__shares__" {
			continue
		}
		if !activeIDs[id] {
			delete(c.services, id)
			delete(c.labels, id)
		}
	}
}

// Begin starts tracking a proxied request (HTTP or WebSocket) and returns a
// completion callback that must be invoked exactly once.
func (c *Collector) Begin(sc *ServiceCounters, isWS bool) func(bytesIn, bytesOut int64, failed bool) {
	if c == nil {
		return func(int64, int64, bool) {}
	}
	start := time.Now()
	c.requests.Add(1)
	if isWS {
		c.activeWS.Add(1)
	} else {
		c.activeHTTP.Add(1)
	}
	if sc != nil {
		sc.Requests.Add(1)
		if isWS {
			sc.ActiveWS.Add(1)
			sc.TotalWS.Add(1)
		} else {
			sc.ActiveHTTP.Add(1)
		}
	}

	return func(bytesIn, bytesOut int64, failed bool) {
		elapsed := time.Since(start).Nanoseconds()
		if isWS {
			c.activeWS.Add(-1)
		} else {
			c.activeHTTP.Add(-1)
			c.httpCount.Add(1)
			c.httpNanos.Add(elapsed)
		}
		if bytesIn > 0 {
			c.bytesIn.Add(bytesIn)
		}
		if bytesOut > 0 {
			c.bytesOut.Add(bytesOut)
		}
		if failed {
			c.errors.Add(1)
		}
		if sc != nil {
			if isWS {
				sc.ActiveWS.Add(-1)
			} else {
				sc.ActiveHTTP.Add(-1)
				sc.HTTPCount.Add(1)
				sc.HTTPNanos.Add(elapsed)
			}
			if bytesIn > 0 {
				sc.BytesIn.Add(bytesIn)
			}
			if bytesOut > 0 {
				sc.BytesOut.Add(bytesOut)
			}
			if failed {
				sc.Errors.Add(1)
			}
		}
	}
}

// Snapshot returns a sorted copy of all live counters.
func (c *Collector) Snapshot() Snapshot {
	if c == nil {
		return Snapshot{Services: []ServiceSnapshot{}}
	}
	snap := Snapshot{
		StartedAt:      c.startedAt,
		UptimeSeconds:  int64(time.Since(c.startedAt).Seconds()),
		Requests:       c.requests.Load(),
		Errors:         c.errors.Load(),
		ActiveRequests: c.activeHTTP.Load(),
		ActiveWS:       c.activeWS.Load(),
		BytesIn:        c.bytesIn.Load(),
		BytesOut:       c.bytesOut.Load(),
	}
	if n := c.httpCount.Load(); n > 0 {
		snap.AvgMillis = float64(c.httpNanos.Load()) / float64(n) / 1e6
	}

	type pair struct {
		id  string
		sc  *ServiceCounters
		lbl serviceLabel
	}
	c.mu.RLock()
	pairs := make([]pair, 0, len(c.services))
	for id, sc := range c.services {
		pairs = append(pairs, pair{id: id, sc: sc, lbl: c.labels[id]})
	}
	c.mu.RUnlock()

	snap.Services = make([]ServiceSnapshot, 0, len(pairs))
	for _, p := range pairs {
		ss := ServiceSnapshot{
			ID:         p.id,
			Name:       p.lbl.Name,
			Path:       p.lbl.Path,
			Requests:   p.sc.Requests.Load(),
			Errors:     p.sc.Errors.Load(),
			BytesIn:    p.sc.BytesIn.Load(),
			BytesOut:   p.sc.BytesOut.Load(),
			ActiveHTTP: p.sc.ActiveHTTP.Load(),
			ActiveWS:   p.sc.ActiveWS.Load(),
		}
		if n := p.sc.HTTPCount.Load(); n > 0 {
			ss.AvgMillis = float64(p.sc.HTTPNanos.Load()) / float64(n) / 1e6
		}
		snap.Services = append(snap.Services, ss)
	}
	sort.Slice(snap.Services, func(i, j int) bool {
		if snap.Services[i].Requests != snap.Services[j].Requests {
			return snap.Services[i].Requests > snap.Services[j].Requests
		}
		return snap.Services[i].ID < snap.Services[j].ID
	})
	return snap
}
