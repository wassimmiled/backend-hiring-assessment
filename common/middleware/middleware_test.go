package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func serve(h http.Handler, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if mutate != nil {
		mutate(req)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestRequireAuth(t *testing.T) {
	var got string
	h := RequireAuth(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		got = UserIDFromRequest(r).String()
		rw.WriteHeader(http.StatusNoContent)
	}))

	for name, tt := range map[string]struct {
		header string
		want   int
	}{
		"missing":          {"", http.StatusUnauthorized},
		"not a uuid":       {"user-1", http.StatusUnauthorized},
		"sql-ish":          {"1' OR '1'='1", http.StatusUnauthorized},
		"valid":            {"00000000-0000-0000-0000-000000000001", http.StatusNoContent},
		"valid upper case": {"AAAAAAAA-0000-0000-0000-00000000000B", http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			rec := serve(h, func(r *http.Request) { r.Header.Set("Authorization", tt.header) })
			assert.Equal(t, tt.want, rec.Code)
		})
	}

	t.Run("normalizes the user id to lower case", func(t *testing.T) {
		serve(h, func(r *http.Request) { r.Header.Set("Authorization", "AAAAAAAA-0000-0000-0000-00000000000B") })
		assert.Equal(t, "aaaaaaaa-0000-0000-0000-00000000000b", got)
	})
}

func TestSecurityHeaders(t *testing.T) {
	rec := serve(SecurityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})), nil)

	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
}

func TestRequestLogger(t *testing.T) {
	h := RequestLogger(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	t.Run("generates a request id", func(t *testing.T) {
		assert.NotEmpty(t, serve(h, nil).Header().Get("X-Request-ID"))
	})

	t.Run("keeps the caller's request id", func(t *testing.T) {
		rec := serve(h, func(r *http.Request) { r.Header.Set("X-Request-ID", "abc") })
		assert.Equal(t, "abc", rec.Header().Get("X-Request-ID"))
	})
}

func TestRateLimit(t *testing.T) {
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})

	t.Run("rejects beyond the burst, per client", func(t *testing.T) {
		h := RateLimit(0.001, 2)(ok)
		from := func(addr string) func(*http.Request) { return func(r *http.Request) { r.RemoteAddr = addr } }

		assert.Equal(t, http.StatusOK, serve(h, from("1.2.3.4:1000")).Code)
		assert.Equal(t, http.StatusOK, serve(h, from("1.2.3.4:1001")).Code)
		rec := serve(h, from("1.2.3.4:1002"))
		assert.Equal(t, http.StatusTooManyRequests, rec.Code)
		assert.NotEmpty(t, rec.Header().Get("Retry-After"))

		assert.Equal(t, http.StatusOK, serve(h, from("5.6.7.8:1000")).Code, "another client is not affected")
	})

	t.Run("is disabled by a non-positive rate", func(t *testing.T) {
		h := RateLimit(0, 0)(ok)
		for range 100 {
			require.Equal(t, http.StatusOK, serve(h, nil).Code)
		}
	})
}

func TestCORS(t *testing.T) {
	ok := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusOK) })
	h := CORS([]string{"https://app.example.com"})(ok)

	t.Run("allows a listed origin", func(t *testing.T) {
		rec := serve(h, func(r *http.Request) { r.Header.Set("Origin", "https://app.example.com") })
		assert.Equal(t, "https://app.example.com", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Contains(t, rec.Header().Get("Vary"), "Origin")
	})

	t.Run("ignores an unlisted origin", func(t *testing.T) {
		rec := serve(h, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example.com") })
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("answers the preflight", func(t *testing.T) {
		rec := serve(h, func(r *http.Request) {
			r.Method = http.MethodOptions
			r.Header.Set("Origin", "https://app.example.com")
			r.Header.Set("Access-Control-Request-Method", "PATCH")
		})
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), "PATCH")
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key")
	})

	t.Run("is disabled without allowed origins", func(t *testing.T) {
		rec := serve(CORS(nil)(ok), func(r *http.Request) { r.Header.Set("Origin", "https://app.example.com") })
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})
}

func TestClientIP(t *testing.T) {
	trusted, err := ParseCIDRs([]string{"10.0.0.0/8"})
	require.NoError(t, err)

	req := func(peer, forwarded string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = peer + ":4000"

		if forwarded != "" {
			r.Header.Set("X-Forwarded-For", forwarded)
		}

		return r
	}

	assert.Equal(t, "203.0.113.9", ClientIP(req("203.0.113.9", ""), trusted), "direct client")
	assert.Equal(t, "203.0.113.9", ClientIP(req("203.0.113.9", "1.1.1.1"), trusted), "a forged header from an untrusted peer is ignored")
	assert.Equal(t, "198.51.100.7", ClientIP(req("10.0.0.5", "198.51.100.7"), trusted), "the client behind a trusted proxy")
	assert.Equal(t, "198.51.100.7", ClientIP(req("10.0.0.5", "6.6.6.6, 198.51.100.7, 10.0.0.9"), trusted), "forged entries on the left are skipped, trusted hops on the right too")
	assert.Equal(t, "10.0.0.5", ClientIP(req("10.0.0.5", ""), trusted), "no forwarded header: the proxy itself")

	_, err = ParseCIDRs([]string{"not-a-network"})
	assert.Error(t, err)
}

func TestMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ads/{adID}", func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusNoContent) })
	h := NewMetrics(reg).Middleware(mux)

	for _, path := range []string{"/ads/1", "/ads/2", "/nowhere/at/all"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	families, err := reg.Gather()
	require.NoError(t, err)

	counts := map[string]float64{}

	for _, family := range families {
		if family.GetName() != "http_requests_total" {
			continue
		}

		for _, metric := range family.GetMetric() {
			key := ""
			for _, label := range metric.GetLabel() {
				key += label.GetValue() + "|"
			}

			counts[key] = metric.GetCounter().GetValue()
		}
	}

	assert.Equal(t, map[string]float64{
		"GET|GET /ads/{adID}|204|": 2, // two different ids, one series: the cardinality stays bounded
		"GET|unmatched|404|":       1,
	}, counts)
}
