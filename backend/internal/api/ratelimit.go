package api

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// tokenBucket implements a lightweight fixed-window/refill rate limiter without
// external dependencies so go.mod remains unchanged.
type bucket struct {
	tokens   float64
	lastSeen time.Time
}

type rateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	rate     float64 // tokens per second
	burst    float64
	maxKeys  int
	ttl      time.Duration
	lastTrim time.Time
}

func newRateLimiter(perSecond, burst float64, maxKeys int, ttl time.Duration) *rateLimiter {
	return &rateLimiter{
		buckets: make(map[string]*bucket),
		rate:    perSecond,
		burst:   burst,
		maxKeys: maxKeys,
		ttl:     ttl,
	}
}

func (l *rateLimiter) allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastTrim) > l.ttl || len(l.buckets) >= l.maxKeys {
		for k, b := range l.buckets {
			if now.Sub(b.lastSeen) > l.ttl {
				delete(l.buckets, k)
			}
		}
		l.lastTrim = now
		if len(l.buckets) >= l.maxKeys {
			if _, exists := l.buckets[key]; !exists {
				return false
			}
		}
	}
	b, ok := l.buckets[key]
	if !ok {
		l.buckets[key] = &bucket{tokens: l.burst - 1, lastSeen: now}
		return true
	}
	elapsed := now.Sub(b.lastSeen).Seconds()
	b.tokens += elapsed * l.rate
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.lastSeen = now
	if b.tokens < 1 {
		return false
	}
	b.tokens -= 1
	return true
}

func clientKey(r *http.Request, trustProxy bool) string {
	// Only inspect proxy headers when explicitly running behind a trusted reverse proxy.
	if trustProxy {
		if cf := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cf != "" {
			if ip := net.ParseIP(cf); ip != nil {
				return ip.String()
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			// Use the rightmost valid IP (appended by the trusted edge proxy) rather
			// than the client-spoofable leftmost prefix.
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil {
					return ip.String()
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	if host == "" {
		return "unknown"
	}
	return host
}
