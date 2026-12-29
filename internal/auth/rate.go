package auth

import (
	"sort"
	"sync"
	"time"
)

const maxLimiterKeys = 10000

// RateLimiter bounds repeated failures (login / TOTP attempts) per key within a sliding window.
type RateLimiter struct {
	maxFailures int
	window      time.Duration
	mu          sync.Mutex
	failures    map[string][]time.Time
}

// NewRateLimiter creates a bounded sliding-window failure limiter.
func NewRateLimiter(maxFailures int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		maxFailures: maxFailures,
		window:      window,
		failures:    make(map[string][]time.Time),
	}
}

// IsBlocked reports whether key has reached maxFailures within window.
func (l *RateLimiter) IsBlocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(key)
	l.sweepIfLargeLocked()
	return len(l.failures[key]) >= l.maxFailures
}

// RecordFailure records a failure timestamp for key.
func (l *RateLimiter) RecordFailure(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(key)
	l.failures[key] = append(l.failures[key], time.Now())
	l.sweepIfLargeLocked()
}

// Reset clears recorded failures for key.
func (l *RateLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, key)
}

func (l *RateLimiter) pruneLocked(key string) {
	cutoff := time.Now().Add(-l.window)
	times := l.failures[key]
	if len(times) == 0 {
		return
	}
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, key)
	} else {
		l.failures[key] = kept
	}
}

func (l *RateLimiter) sweepIfLargeLocked() {
	if len(l.failures) <= maxLimiterKeys {
		return
	}
	cutoff := time.Now().Add(-l.window)
	for k, times := range l.failures {
		kept := times[:0]
		for _, t := range times {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.failures, k)
		} else {
			l.failures[k] = kept
		}
	}
	if len(l.failures) <= maxLimiterKeys {
		return
	}
	// Batch-evict down to 90% capacity (lowest-count / oldest entries first) so an
	// IP-flood attacker can neither evict actively blocked keys nor trigger O(N log N)
	// full sorts on every subsequent request.
	targetCap := maxLimiterKeys * 9 / 10
	excess := len(l.failures) - targetCap
	type candidate struct {
		key      string
		count    int
		lastSeen time.Time
	}
	cands := make([]candidate, 0, len(l.failures))
	for k, times := range l.failures {
		last := times[len(times)-1]
		cands = append(cands, candidate{key: k, count: len(times), lastSeen: last})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].count != cands[j].count {
			return cands[i].count < cands[j].count
		}
		return cands[i].lastSeen.Before(cands[j].lastSeen)
	})
	for i := 0; i < excess && i < len(cands); i++ {
		delete(l.failures, cands[i].key)
	}
}
