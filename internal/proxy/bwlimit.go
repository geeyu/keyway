package proxy

import (
	"context"
	"io"
	"sync"
	"time"

	xrate "golang.org/x/time/rate"
)

const (
	minBurstBytes = 64 << 10 // 64 KiB
	maxBurstBytes = 1 << 20  // 1 MiB
)

type serviceBucket struct {
	limit int64
	burst int
	up    *xrate.Limiter
	down  *xrate.Limiter
}

// BandwidthPool maintains shared per-service upload and download token buckets
// so concurrent connections to the same service share its configured bandwidth cap.
type BandwidthPool struct {
	mu      sync.Mutex
	buckets map[string]*serviceBucket
}

// NewBandwidthPool creates a shared per-service bandwidth limiter pool.
func NewBandwidthPool() *BandwidthPool {
	return &BandwidthPool{buckets: make(map[string]*serviceBucket)}
}

// Prune drops limiters for services that no longer exist.
func (p *BandwidthPool) Prune(activeIDs map[string]bool) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for id := range p.buckets {
		if !activeIDs[id] {
			delete(p.buckets, id)
		}
	}
}

func (p *BandwidthPool) get(serviceID string, bytesPerSec int64) *serviceBucket {
	p.mu.Lock()
	defer p.mu.Unlock()

	if b, ok := p.buckets[serviceID]; ok && b.limit == bytesPerSec {
		return b
	}
	burst := computeBurst(bytesPerSec)
	up := xrate.NewLimiter(xrate.Limit(bytesPerSec), burst)
	down := xrate.NewLimiter(xrate.Limit(bytesPerSec), burst)
	// Spend initial burst so throttling applies from the first bytes.
	now := time.Now()
	up.AllowN(now, burst)
	down.AllowN(now, burst)
	b := &serviceBucket{limit: bytesPerSec, burst: burst, up: up, down: down}
	p.buckets[serviceID] = b
	return b
}

func computeBurst(bytesPerSec int64) int {
	b := bytesPerSec / 2
	if b < minBurstBytes {
		b = minBurstBytes
	}
	if b > maxBurstBytes {
		b = maxBurstBytes
	}
	return int(b)
}

// WrapUpload wraps r with the service's shared upload limiter.
func (p *BandwidthPool) WrapUpload(ctx context.Context, serviceID string, bytesPerSec int64, r io.ReadCloser) io.ReadCloser {
	if p == nil || bytesPerSec <= 0 || r == nil {
		return r
	}
	b := p.get(serviceID, bytesPerSec)
	return &limitedReadCloser{rc: r, limiter: b.up, burst: b.burst, ctx: ctx}
}

// WrapDownload wraps r with the service's shared download limiter.
func (p *BandwidthPool) WrapDownload(ctx context.Context, serviceID string, bytesPerSec int64, r io.ReadCloser) io.ReadCloser {
	if p == nil || bytesPerSec <= 0 || r == nil {
		return r
	}
	b := p.get(serviceID, bytesPerSec)
	return &limitedReadCloser{rc: r, limiter: b.down, burst: b.burst, ctx: ctx}
}

type limitedReadCloser struct {
	rc      io.ReadCloser
	limiter *xrate.Limiter
	burst   int
	ctx     context.Context
}

func (l *limitedReadCloser) Read(p []byte) (int, error) {
	if len(p) > l.burst {
		p = p[:l.burst]
	}
	n, err := l.rc.Read(p)
	if n > 0 {
		if werr := l.limiter.WaitN(l.ctx, n); werr != nil {
			return n, werr
		}
	}
	return n, err
}

func (l *limitedReadCloser) Close() error {
	return l.rc.Close()
}
