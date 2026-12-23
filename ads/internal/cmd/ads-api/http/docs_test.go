package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocs(t *testing.T) {
	srv := httptest.NewServer(NewRouter(Usecases{}))
	defer srv.Close()

	t.Run("serves the OpenAPI document", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/openapi.yaml")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "application/yaml", resp.Header.Get("Content-Type"))
	})

	t.Run("serves Swagger UI", func(t *testing.T) {
		resp, err := http.Get(srv.URL + "/docs")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
	})
}

func TestHealthAndReady(t *testing.T) {
	t.Run("ready succeeds when the dependencies are up", func(t *testing.T) {
		srv := httptest.NewServer(NewRouter(Usecases{Ready: func(context.Context) error { return nil }}))
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ready")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
	})

	t.Run("ready fails when a dependency is down while health still succeeds", func(t *testing.T) {
		srv := httptest.NewServer(NewRouter(Usecases{Ready: func(context.Context) error { return errors.New("db down") }}))
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ready")
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

		resp2, err := http.Get(srv.URL + "/health")
		require.NoError(t, err)
		defer resp2.Body.Close()
		assert.Equal(t, http.StatusOK, resp2.StatusCode)
	})
}
