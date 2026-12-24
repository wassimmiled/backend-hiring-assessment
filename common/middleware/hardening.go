package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/problem"
	"golang.org/x/time/rate"
)

// SecurityHeaders sets the response headers that stop browsers from guessing content types or framing the API.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		rw.Header().Set("X-Frame-Options", "DENY")
		rw.Header().Set("Referrer-Policy", "no-referrer")

		next.ServeHTTP(rw, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// RequestLogger tags every request with an identifier (the caller's X-Request-ID when present, a generated one otherwise), echoes it in the response and logs the outcome. Health probes are not logged and the query string never is, as it may carry personal data.
func RequestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" || len(requestID) > 64 {
			requestID = newRequestID()
		}

		rw.Header().Set("X-Request-ID", requestID)

		recorder := &statusRecorder{ResponseWriter: rw, status: http.StatusOK}
		start := time.Now()

		next.ServeHTTP(recorder, r)

		if r.URL.Path == "/health" || r.URL.Path == "/ready" {
			return
		}

		slog.InfoContext(r.Context(), "request",
			"request_id", requestID,
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func newRequestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimit limits each client IP to rps requests per second with bursts of burst, and answers 429 beyond. The counters live in the memory of the instance, so with several instances the effective limit is multiplied; a gateway remains the right place for a global limit. A non-positive rps disables the limit.
//
// The client is identified by the TCP peer address. Behind a load balancer every client would look alike, so when the peer is one of trustedProxies the client is read from X-Forwarded-For instead (the closest entry that is not itself a trusted proxy). From anyone else the header is ignored, as any caller can forge it.
func RateLimit(rps float64, burst int, trustedProxies ...*net.IPNet) func(http.Handler) http.Handler {
	return rateLimit(rps, burst, time.Now, trustedProxies)
}

// rateLimit is RateLimit with an injectable clock.
func rateLimit(rps float64, burst int, clock func() time.Time, trustedProxies []*net.IPNet) func(http.Handler) http.Handler {
	if rps <= 0 {
		return func(next http.Handler) http.Handler { return next }
	}

	var (
		mu        sync.Mutex
		visitors  = make(map[string]*visitor)
		lastSweep = clock()
	)

	allow := func(ip string) bool {
		mu.Lock()
		defer mu.Unlock()

		now := clock()
		if now.Sub(lastSweep) > time.Minute {
			for key, v := range visitors {
				if now.Sub(v.lastSeen) > 10*time.Minute {
					delete(visitors, key)
				}
			}

			lastSweep = now
		}

		v, ok := visitors[ip]
		if !ok {
			v = &visitor{limiter: rate.NewLimiter(rate.Limit(rps), burst)}
			visitors[ip] = v
		}

		v.lastSeen = now

		return v.limiter.Allow()
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if !allow(ClientIP(r, trustedProxies)) {
				problem.WriteRetry(rw, http.StatusTooManyRequests, "rate_limited", "too many requests, slow down", 1)

				return
			}

			next.ServeHTTP(rw, r)
		})
	}
}

// ClientIP returns the address of the caller: the TCP peer, or, when that peer is a trusted proxy, the client it forwarded.
func ClientIP(r *http.Request, trustedProxies []*net.IPNet) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}

	if !isTrusted(peer, trustedProxies) {
		return peer
	}

	// Each proxy appends the address it received the request from: walk the chain from the end, skipping our own proxies.
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(forwarded[i])
		if net.ParseIP(candidate) == nil {
			continue
		}

		if !isTrusted(candidate, trustedProxies) {
			return candidate
		}
	}

	return peer
}

func isTrusted(ip string, trusted []*net.IPNet) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}

	for _, network := range trusted {
		if network.Contains(parsed) {
			return true
		}
	}

	return false
}

// ParseCIDRs parses networks such as "10.0.0.0/8".
func ParseCIDRs(items []string) ([]*net.IPNet, error) {
	networks := make([]*net.IPNet, 0, len(items))

	for _, item := range items {
		_, network, err := net.ParseCIDR(item)
		if err != nil {
			return nil, fmt.Errorf("invalid network %q: %w", item, err)
		}

		networks = append(networks, network)
	}

	return networks, nil
}
