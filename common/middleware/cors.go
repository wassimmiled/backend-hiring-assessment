package middleware

import (
	"net/http"
	"slices"
	"strings"
)

// CORS lets browsers on the given origins call the API. With no allowed origin it does nothing: same-origin only, which is the safe default. A "*" origin is deliberately not supported, as the API authenticates with a header a browser could be tricked into sending.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	if len(allowedOrigins) == 0 {
		return func(next http.Handler) http.Handler { return next }
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(rw, r)

				return
			}

			// The answer depends on the Origin header: caches must not serve it to another origin.
			rw.Header().Add("Vary", "Origin")

			if !slices.Contains(allowedOrigins, origin) {
				next.ServeHTTP(rw, r)

				return
			}

			rw.Header().Set("Access-Control-Allow-Origin", origin)
			rw.Header().Set("Access-Control-Expose-Headers", "ETag, Retry-After, X-Request-ID")

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				rw.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
				rw.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, If-None-Match, X-Request-ID")
				rw.Header().Set("Access-Control-Max-Age", "600")
				rw.WriteHeader(http.StatusNoContent)

				return
			}

			next.ServeHTTP(rw, r)
		})
	}
}

// SplitList turns a comma separated setting into its non-empty, trimmed items.
func SplitList(s string) []string {
	var items []string

	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}

	return items
}
