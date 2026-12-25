package functions

import (
	"sync"
	"time"
)

type tokenBucket struct {
	tokens     float64
	lastRefill time.Time
}

// rpmLimiter enforces per-function requests-per-minute token bucket quotas in memory.
type rpmLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
}

func newRPMLimiter() *rpmLimiter {
	return &rpmLimiter{
		buckets: make(map[string]*tokenBucket),
	}
}

// Allow consumes one request token for key at the given rpm rate, returning false when throttled.
func (l *rpmLimiter) Allow(key string, rpm int, now time.Time) bool {
	if l == nil || rpm <= 0 {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) > 4096 {
		cutoff := now.Add(-5 * time.Minute)
		for k, b := range l.buckets {
			if b.lastRefill.Before(cutoff) {
				delete(l.buckets, k)
			}
		}
	}

	b, ok := l.buckets[key]
	if !ok {
		l.buckets[key] = &tokenBucket{
			tokens:     float64(rpm - 1),
			lastRefill: now,
		}
		return true
	}
	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * (float64(rpm) / 60.0)
		if b.tokens > float64(rpm) {
			b.tokens = float64(rpm)
		}
		b.lastRefill = now
	}
	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}
