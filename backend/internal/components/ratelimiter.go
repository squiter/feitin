package components

import (
	"sync"
	"time"
)

// RateLimiter enforces sliding-window request limits per key in memory.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	now     func() time.Time
	buckets map[string][]time.Time
}

// NewRateLimiter creates an in-memory sliding-window limiter.
func NewRateLimiter(limit int, window time.Duration, now func() time.Time) *RateLimiter {
	if now == nil {
		now = time.Now
	}
	return &RateLimiter{
		limit:   limit,
		window:  window,
		now:     now,
		buckets: make(map[string][]time.Time),
	}
}

// Allow records one attempt for key and reports whether it falls within the allowed rate.
func (rl *RateLimiter) Allow(key string) bool {
	if rl == nil || rl.limit <= 0 || rl.window <= 0 {
		return true
	}

	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	cutoff := now.Add(-rl.window)

	if len(rl.buckets) > 1024 {
		rl.pruneExpiredLocked(cutoff)
	}

	hits := rl.buckets[key]
	kept := hits[:0]
	for _, ts := range hits {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}

	if len(kept) >= rl.limit {
		rl.buckets[key] = kept
		return false
	}

	kept = append(kept, now)
	rl.buckets[key] = kept
	return true
}

func (rl *RateLimiter) pruneExpiredLocked(cutoff time.Time) {
	for key, hits := range rl.buckets {
		kept := hits[:0]
		for _, ts := range hits {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) == 0 {
			delete(rl.buckets, key)
		} else {
			rl.buckets[key] = kept
		}
	}
}
