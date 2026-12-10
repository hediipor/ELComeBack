package main

import (
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// rateLimit allows n requests per IP per window.
// shortcut: counts are in memory and per instance, move to Postgres if Cloud Run runs several.
func rateLimit(n int, window time.Duration, reject http.HandlerFunc) func(http.Handler) http.Handler {
	var mu sync.Mutex
	var start time.Time
	hits := map[string]int{}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := clientIP(r)
			mu.Lock()
			if time.Since(start) >= window {
				start = time.Now()
				clear(hits)
			}
			hits[ip]++
			over := hits[ip] > n
			mu.Unlock()
			if over {
				reject(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request) string {
	// On Cloud Run (K_SERVICE is set) Google appends the real IP last.
	// Anywhere else the header is whatever the caller typed, so ignore it.
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" && os.Getenv("K_SERVICE") != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
