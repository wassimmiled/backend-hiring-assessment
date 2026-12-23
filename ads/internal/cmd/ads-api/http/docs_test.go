package http

import (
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
