package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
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

// A third-party file loaded by the documentation page must be pinned to an exact version and checked by the browser against a hash.
func TestSwaggerUIResourcesArePinnedAndChecked(t *testing.T) {
	rec := httptest.NewRecorder()

	handlerDocs().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))

	page := rec.Body.String()

	resources := regexp.MustCompile(`(?s)<(?:link|script)\b[^>]*?(?:href|src)="(https://[^"]+)"[^>]*>`).FindAllStringSubmatch(page, -1)
	require.NotEmpty(t, resources, "the page loads Swagger UI from a CDN")

	for _, resource := range resources {
		url, tag := resource[1], resource[0]

		assert.Regexp(t, `@\d+\.\d+\.\d+/`, url, "%s must be pinned to an exact version, not a range like @5", url)
		assert.Regexp(t, `integrity="sha384-[A-Za-z0-9+/=]{64}"`, tag, "%s needs a Subresource Integrity hash", url)
		assert.Contains(t, tag, `crossorigin="anonymous"`, "%s: the integrity check needs CORS", url)
	}
}
