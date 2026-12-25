package api

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

const maxRateLimitBuckets = 10000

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
		if len(l.buckets) >= maxRateLimitBuckets {
			// Sweep expired buckets first; if still at capacity, evict the oldest quarter.
			for k, existing := range l.buckets {
				evict := existing.evictAfter
				if evict <= 0 {
					evict = 10 * time.Minute
				}
				if now.Sub(existing.lastSeen) > evict {
					delete(l.buckets, k)
				}
			}
			l.lastGC = now
			if len(l.buckets) >= maxRateLimitBuckets {
				target := maxRateLimitBuckets * 3 / 4
				for len(l.buckets) > target {
					var oldestKey string
					var oldestSeen time.Time
					first := true
					for k, existing := range l.buckets {
						if first || existing.lastSeen.Before(oldestSeen) {
							oldestKey = k
							oldestSeen = existing.lastSeen
							first = false
						}
					}
					if oldestKey == "" {
						break
					}
					delete(l.buckets, oldestKey)
				}
			}
		}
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

var (
	cgnatPrefix    = netip.MustParsePrefix("100.64.0.0/10")
	testNet1Prefix = netip.MustParsePrefix("192.0.2.0/24")
)

func parseCleanIP(raw string) (netip.Addr, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return netip.Addr{}, false
	}
	if host, _, err := net.SplitHostPort(s); err == nil && host != "" {
		s = host
	}
	s = strings.Trim(s, "[]")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func isPrivateOrLocalAddr(addr netip.Addr) bool {
	a := addr.Unmap()
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsUnspecified() || cgnatPrefix.Contains(a)
}

func isTrustedProxyAddr(host string) bool {
	if host == "" {
		return true
	}
	addr, ok := parseCleanIP(host)
	if !ok {
		return false
	}
	return isPrivateOrLocalAddr(addr) || testNet1Prefix.Contains(addr)
}

// ClientIP extracts the caller IP address safely from proxy headers (only when connected through
// a trusted local/private reverse proxy) or falls back to RemoteAddr.
// Walking X-Forwarded-For right-to-left prevents client-spoofed left-side IP injection.
func ClientIP(r *http.Request) string {
	remoteHost := ""
	if host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil && host != "" {
		remoteHost = strings.Trim(host, "[]")
	} else if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		remoteHost = strings.Trim(addr, "[]")
	}

	if isTrustedProxyAddr(remoteHost) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			var fallbackPrivate string
			for i := len(parts) - 1; i >= 0; i-- {
				addr, ok := parseCleanIP(parts[i])
				if !ok {
					continue
				}
				if !isPrivateOrLocalAddr(addr) {
					return addr.String()
				}
				if fallbackPrivate == "" {
					fallbackPrivate = addr.String()
				}
			}
			if xrip, ok := parseCleanIP(r.Header.Get("X-Real-IP")); ok {
				return xrip.String()
			}
			if fallbackPrivate != "" {
				return fallbackPrivate
			}
		}
		if xrip, ok := parseCleanIP(r.Header.Get("X-Real-IP")); ok {
			return xrip.String()
		}
	}

	if remoteHost != "" {
		return remoteHost
	}
	return "unknown"
}
