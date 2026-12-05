package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type tokenBucket struct {
	tokens     float64
	lastSeen   time.Time
	evictAfter time.Duration
}

type rateLimiter struct {
	mu      sync.Mutex
	buckets map[string]*tokenBucket
	lastGC  time.Time
	nowFunc func() time.Time
}

func newRateLimiter() *rateLimiter {
	now := time.Now
	return &rateLimiter{
		buckets: make(map[string]*tokenBucket),
		lastGC:  now(),
		nowFunc: now,
	}
}

func (l *rateLimiter) now() time.Time {
	if l != nil && l.nowFunc != nil {
		return l.nowFunc()
	}
	return time.Now()
}

// allowPerHour consumes one token for bucket+ip under ratePerHour refill and burst capacity.
func (l *rateLimiter) allowPerHour(bucket, ip string, ratePerHour float64, burst int) bool {
	if ratePerHour <= 0 {
		return true
	}
	return l.allow(bucket, ip, ratePerHour/60.0, burst)
}

// allow consumes one token for bucket+ip under ratePerMin refill and burst capacity.
func (l *rateLimiter) allow(bucket, ip string, ratePerMin float64, burst int) bool {
	if l == nil || ratePerMin <= 0 || burst <= 0 {
		return true
	}
	now := l.now()
	key := bucket + ":" + ip

	evictAfter := time.Duration(float64(burst)/(ratePerMin/60.0))*time.Second + 5*time.Minute
	if evictAfter < 10*time.Minute {
		evictAfter = 10 * time.Minute
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastGC) > 5*time.Minute || (len(l.buckets) > 2000 && now.Sub(l.lastGC) > time.Minute) {
		for k, b := range l.buckets {
			evict := b.evictAfter
			if evict <= 0 {
				evict = 10 * time.Minute
			}
			if now.Sub(b.lastSeen) > evict {
				delete(l.buckets, k)
			}
		}
		l.lastGC = now
	}

	b, ok := l.buckets[key]
	if !ok {
		b = &tokenBucket{
			tokens:     float64(burst),
			lastSeen:   now,
			evictAfter: evictAfter,
		}
		l.buckets[key] = b
	} else {
		elapsed := now.Sub(b.lastSeen).Seconds()
		if elapsed > 0 {
			b.tokens += elapsed * (ratePerMin / 60.0)
			if b.tokens > float64(burst) {
				b.tokens = float64(burst)
			}
		}
		b.lastSeen = now
		b.evictAfter = evictAfter
	}

	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}

// ClientIP extracts the caller IP address from proxy headers or RemoteAddr.
func ClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if first := strings.TrimSpace(parts[0]); first != "" {
			return first
		}
	}
	if xrip := strings.TrimSpace(r.Header.Get("X-Real-IP")); xrip != "" {
		return xrip
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "unknown"
}
