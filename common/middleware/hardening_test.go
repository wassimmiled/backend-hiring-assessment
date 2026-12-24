package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimitForgetsClientsThatWentAway(t *testing.T) {
	now := time.Now()
	ok := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	// One token per client and almost no refill: a second request is only allowed if the client was forgotten.
	h := rateLimit(0.0001, 1, func() time.Time { return now }, nil)(ok)
	from := func(addr string) func(*http.Request) { return func(r *http.Request) { r.RemoteAddr = addr } }

	require.Equal(t, http.StatusOK, serve(h, from("1.1.1.1:1")).Code)
	require.Equal(t, http.StatusTooManyRequests, serve(h, from("1.1.1.1:2")).Code)

	now = now.Add(11 * time.Minute) // idle for more than 10 minutes, and a sweep is due

	require.Equal(t, http.StatusOK, serve(h, from("2.2.2.2:1")).Code, "any request triggers the sweep")
	assert.Equal(t, http.StatusOK, serve(h, from("1.1.1.1:3")).Code, "the idle client was removed and starts afresh")
}

func TestRequestLoggerSkipsProbes(t *testing.T) {
	h := RequestLogger(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	for _, path := range []string{"/health", "/ready", "/ads"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		assert.NotEmpty(t, rec.Header().Get("X-Request-ID"), path)
	}
}

func TestClientIPWithAnAddressWithoutPort(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "not-an-address"

	assert.Equal(t, "not-an-address", ClientIP(r, nil))

	trusted, err := ParseCIDRs([]string{"10.0.0.0/8"})
	require.NoError(t, err)

	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	assert.Equal(t, "not-an-address", ClientIP(r, trusted), "an unparsable peer is never trusted")
}

func TestCORSLeavesRequestsWithoutOriginAlone(t *testing.T) {
	called := false
	h := CORS([]string{"https://app.example.com"})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))

	rec := serve(h, nil)

	assert.True(t, called)
	assert.Empty(t, rec.Header().Get("Vary"))
}

func TestSplitList(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, SplitList(" a, ,b ,"))
	assert.Empty(t, SplitList(""))
}
