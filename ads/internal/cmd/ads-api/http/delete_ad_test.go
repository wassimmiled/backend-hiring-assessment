package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

func TestHandlerDeleteAd(t *testing.T) {
	newServer := func(fn usecase.DeleteAdFunc) *httptest.Server {
		mux := http.NewServeMux()
		mux.Handle("DELETE /ads/{adID}", middleware.RequireAuth(handlerDeleteAd(fn)))

		return httptest.NewServer(mux)
	}

	do := func(t *testing.T, srv *httptest.Server, path, auth string) int {
		t.Helper()

		req, err := http.NewRequest(http.MethodDelete, srv.URL+path, nil)
		require.NoError(t, err)

		if auth != "" {
			req.Header.Set("Authorization", auth)
		}

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		return resp.StatusCode
	}

	tests := []struct {
		name string
		err  error
		path string
		auth string
		want int
	}{
		{name: "204 on success", path: "/ads/42", auth: "00000000-0000-0000-0000-000000000001", want: http.StatusNoContent},
		{name: "401 without auth", path: "/ads/42", want: http.StatusUnauthorized},
		{name: "400 on invalid id", path: "/ads/abc", auth: "00000000-0000-0000-0000-000000000001", want: http.StatusBadRequest},
		{name: "404 when not found", err: adsdao.ErrNotFound, path: "/ads/42", auth: "00000000-0000-0000-0000-000000000001", want: http.StatusNotFound},
		{name: "500 on unexpected error", err: errors.New("boom"), path: "/ads/42", auth: "00000000-0000-0000-0000-000000000001", want: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newServer(func(_ context.Context, _ domain.AdID, _ domain.UserID) error { return tt.err })
			defer srv.Close()

			assert.Equal(t, tt.want, do(t, srv, tt.path, tt.auth))
		})
	}
}
