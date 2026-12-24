package http

import (
	"bytes"
	"context"
	"encoding/json"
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

const owner = "00000000-0000-0000-0000-000000000001"

func patch(t *testing.T, srv *httptest.Server, path, auth string, body any) *http.Response {
	t.Helper()

	raw, err := json.Marshal(body)
	require.NoError(t, err)

	req, err := http.NewRequest(http.MethodPatch, srv.URL+path, bytes.NewReader(raw))
	require.NoError(t, err)

	if auth != "" {
		req.Header.Set("Authorization", auth)
	}

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	return resp
}

func TestHandlerUpdateAd(t *testing.T) {
	newServer := func(fn usecase.UpdateAdFunc) *httptest.Server {
		mux := http.NewServeMux()
		mux.Handle("PATCH /ads/{adID}", middleware.RequireAuth(handlerUpdateAd(fn)))

		return httptest.NewServer(mux)
	}

	t.Run("updates the given fields and returns the ad", func(t *testing.T) {
		var received usecase.UpdateAdRequest
		srv := newServer(func(_ context.Context, req usecase.UpdateAdRequest) (domain.Ad, error) {
			received = req
			return domain.Ad{ID: req.ID, Title: *req.Title, Price: *req.PriceCents, UserID: req.OwnerID}, nil
		})
		defer srv.Close()

		resp := patch(t, srv, "/ads/42", owner, map[string]any{"title": "  new title ", "price": 12.5})
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var got getAdResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, "new title", got.Title)
		assert.Equal(t, int64(1250), got.PriceCents)

		assert.Equal(t, domain.AdID(42), received.ID)
		assert.Equal(t, domain.UserID(owner), received.OwnerID)
		assert.Nil(t, received.PhotoURL, "fields that are not sent stay untouched")
	})

	for name, tt := range map[string]struct {
		path, auth string
		body       any
		err        error
		want       int
	}{
		"401 without auth":         {"/ads/42", "", map[string]any{"title": "x"}, nil, http.StatusUnauthorized},
		"400 invalid id":           {"/ads/abc", owner, map[string]any{"title": "x"}, nil, http.StatusBadRequest},
		"400 empty update":         {"/ads/42", owner, map[string]any{}, nil, http.StatusBadRequest},
		"400 unknown field":        {"/ads/42", owner, map[string]any{"user_id": owner}, nil, http.StatusBadRequest},
		"400 blank title":          {"/ads/42", owner, map[string]any{"title": " "}, nil, http.StatusBadRequest},
		"400 negative price":       {"/ads/42", owner, map[string]any{"price": -1}, nil, http.StatusBadRequest},
		"400 non https photo":      {"/ads/42", owner, map[string]any{"photo_url": "javascript:alert(1)"}, nil, http.StatusBadRequest},
		"404 not found or not own": {"/ads/42", owner, map[string]any{"title": "x"}, adsdao.ErrNotFound, http.StatusNotFound},
		"500 unexpected":           {"/ads/42", owner, map[string]any{"title": "x"}, errors.New("db down"), http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newServer(func(_ context.Context, _ usecase.UpdateAdRequest) (domain.Ad, error) {
				return domain.Ad{}, tt.err
			})
			defer srv.Close()

			resp := patch(t, srv, tt.path, tt.auth, tt.body)
			defer resp.Body.Close()

			assert.Equal(t, tt.want, resp.StatusCode)
		})
	}
}
