package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
