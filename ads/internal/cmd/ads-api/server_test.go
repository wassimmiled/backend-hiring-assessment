package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

func TestNewHandlerRefusesAnInvalidTrustedProxy(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)

	defer db.Close()

	_, err = newHandler(Config{TrustedProxies: []string{"not-a-network"}}, http.NotFoundHandler(), middleware.NewMetrics(newRegistry(db)))

	assert.Error(t, err)
}

func TestNewHandlerAppliesTheProtectionsToEveryRequest(t *testing.T) {
	db, _, err := sqlmock.New()
	require.NoError(t, err)

	defer db.Close()

	cfg := Config{RateLimitRPS: 0.001, RateLimitBurst: 1, CORSAllowedOrigins: []string{"https://app.example.com"}, TrustedProxies: []string{"10.0.0.0/8"}}
	router := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusNoContent) })

	handler, err := newHandler(cfg, router, middleware.NewMetrics(newRegistry(db)))
	require.NoError(t, err)

	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.9:1234"
		req.Header.Set("Origin", "https://app.example.com")

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec
	}

	first := request()

	assert.Equal(t, http.StatusNoContent, first.Code)
	assert.NotEmpty(t, first.Header().Get("X-Request-ID"), "request log")
	assert.Equal(t, "nosniff", first.Header().Get("X-Content-Type-Options"), "security headers")
	assert.Equal(t, "https://app.example.com", first.Header().Get("Access-Control-Allow-Origin"), "CORS")
	assert.Equal(t, http.StatusTooManyRequests, request().Code, "rate limit: the burst of one is spent")
}

func TestServerOptions(t *testing.T) {
	assert.Empty(t, serverOptions(Config{}))
	assert.Empty(t, serverOptions(Config{TLSCertFile: "cert.pem"}), "a certificate without its key does not turn TLS on")
	assert.Len(t, serverOptions(Config{TLSCertFile: "cert.pem", TLSKeyFile: "key.pem"}), 1)
}

func TestPrepareDatabaseDoesNothingWhenNothingIsAsked(t *testing.T) {
	assert.NoError(t, prepareDatabase(context.Background(), Config{}, nil))
}

func TestNewRouterServesTheDocumentationAndTheProbes(t *testing.T) {
	// The router is only built here: no request reaches the database.
	handler := newRouter(Config{}, nil)

	for _, path := range []string{"/health", "/openapi.yaml", "/docs"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		assert.Equal(t, http.StatusOK, rec.Code, path)
	}
}
