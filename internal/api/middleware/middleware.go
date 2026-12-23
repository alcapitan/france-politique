package middleware

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// CacheEntry stores a rendered HTTP response in memory.
type CacheEntry struct {
	Body        []byte
	ContentType string
	ETag        string
	ExpiresAt   time.Time
}

// ResponseCache is a lightweight, bounded in-process HTTP response cache
// designed to sit behind Cloudflare CDN without requiring Redis.
type ResponseCache struct {
	mu      sync.RWMutex
	entries map[string]CacheEntry
	maxSize int
	ttl     time.Duration
}

func NewResponseCache(maxSize int, ttl time.Duration) *ResponseCache {
	return &ResponseCache{
		entries: make(map[string]CacheEntry, 256),
		maxSize: maxSize,
		ttl:     ttl,
	}
}

func (c *ResponseCache) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}

		key := r.URL.RequestURI()
		now := time.Now()

		c.mu.RLock()
		entry, ok := c.entries[key]
		c.mu.RUnlock()

		if ok && now.Before(entry.ExpiresAt) {
			w.Header().Set("Content-Type", entry.ContentType)
			w.Header().Set("ETag", entry.ETag)
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, stale-while-revalidate=600", int(c.ttl.Seconds())))
			w.Header().Set("X-Cache", "HIT")
			if r.Header.Get("If-None-Match") == entry.ETag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(entry.Body)
			return
		}

		rec := &responseRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
			buf:            &bytes.Buffer{},
		}
		next.ServeHTTP(rec, r)

		if rec.statusCode == http.StatusOK && rec.buf.Len() > 0 && rec.buf.Len() <= 2*1024*1024 {
			sum := sha256.Sum256(rec.buf.Bytes())
			etag := `"` + hex.EncodeToString(sum[:8]) + `"`
			ct := rec.Header().Get("Content-Type")
			if ct == "" {
				ct = "application/json"
			}

			c.mu.Lock()
			if len(c.entries) >= c.maxSize {
				// Simple eviction: drop expired entries or clear half
				for k, v := range c.entries {
					if now.After(v.ExpiresAt) {
						delete(c.entries, k)
					}
				}
				if len(c.entries) >= c.maxSize {
					clear(c.entries)
				}
			}
			c.entries[key] = CacheEntry{
				Body:        append([]byte(nil), rec.buf.Bytes()...),
				ContentType: ct,
				ETag:        etag,
				ExpiresAt:   now.Add(c.ttl),
			}
			c.mu.Unlock()

			w.Header().Set("ETag", etag)
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, stale-while-revalidate=600", int(c.ttl.Seconds())))
			w.Header().Set("X-Cache", "MISS")
			if r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}

		w.WriteHeader(rec.statusCode)
		_, _ = w.Write(rec.buf.Bytes())
	})
}

type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	buf        *bytes.Buffer
}

func (r *responseRecorder) WriteHeader(code int) {
	r.statusCode = code
}

func (r *responseRecorder) Write(b []byte) (int, error) {
	return r.buf.Write(b)
}

// IPRateLimiter provides per-IP token-bucket rate limiting.
type IPRateLimiter struct {
	mu       sync.Mutex
	limiters map[string]*visitor
	rps      rate.Limit
	burst    int
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func NewIPRateLimiter(rps float64, burst int) *IPRateLimiter {
	rl := &IPRateLimiter{
		limiters: make(map[string]*visitor),
		rps:      rate.Limit(rps),
		burst:    burst,
	}
	go func() {
		for range time.Tick(5 * time.Minute) {
			rl.mu.Lock()
			for ip, v := range rl.limiters {
				if time.Since(v.lastSeen) > 10*time.Minute {
					delete(rl.limiters, ip)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

func (rl *IPRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := extractIP(r)
		rl.mu.Lock()
		v, ok := rl.limiters[ip]
		if !ok {
			v = &visitor{limiter: rate.NewLimiter(rl.rps, rl.burst)}
			rl.limiters[ip] = v
		}
		v.lastSeen = time.Now()
		allowed := v.limiter.Allow()
		rl.mu.Unlock()

		if !allowed {
			w.Header().Set("Retry-After", "1")
			http.Error(w, `{"title":"Too Many Requests","status":429,"detail":"Rate limit exceeded"}`, http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extractIP(r *http.Request) string {
	if cf := r.Header.Get("CF-Connecting-IP"); cf != "" {
		return cf
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return xff
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
