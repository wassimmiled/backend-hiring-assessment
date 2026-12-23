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

func newImportAdsServer(fn usecase.ImportAdsFunc) *httptest.Server {
	mux := http.NewServeMux()
	mux.Handle("POST /ads/import", middleware.RequireAuth(handlerImportAds(fn)))
	return httptest.NewServer(mux)
}

func neverCalled(t *testing.T) usecase.ImportAdsFunc {
	return func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
		t.Fatal("usecase should not be called")
		return nil, nil
	}
}

func twoAds() importAdsBody {
	return importAdsBody{Ads: []createAdBody{
		{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
		{Title: "scooter", PriceCents: 8000, PhotoURL: "https://example.com/scooter.jpg"},
	}}
}

func TestHandlerImportAds(t *testing.T) {
	t.Run("returns 201 with all generated IDs and passes the request to the usecase", func(t *testing.T) {
		var received usecase.ImportAdsRequest
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = req
			return []domain.AdID{10, 11}, nil
		})
		defer srv.Close()

		b, err := json.Marshal(twoAds())
		require.NoError(t, err)
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads/import", bytes.NewReader(b))
		require.NoError(t, err)
		req.Header.Set("Authorization", "00000000-0000-0000-0000-000000000042")
		req.Header.Set("Idempotency-Key", "import-1")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var got importAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, []int64{10, 11}, got.IDs)

		assert.Equal(t, domain.UserID("00000000-0000-0000-0000-000000000042"), received.OwnerID)
		assert.Equal(t, "import-1", received.IdempotencyKey)
		assert.Equal(t, []usecase.ImportAd{
			{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
			{Title: "scooter", PriceCents: 8000, PhotoURL: "https://example.com/scooter.jpg"},
		}, received.Ads)
	})

	t.Run("returns 201 with empty IDs when body has no ads", func(t *testing.T) {
		srv := newImportAdsServer(neverCalled(t))
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{Ads: []createAdBody{}}, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var got importAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.NotNil(t, got.IDs)
		assert.Empty(t, got.IDs)
	})

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		srv := newImportAdsServer(neverCalled(t))
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{}, "")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 on invalid body", func(t *testing.T) {
		srv := newImportAdsServer(neverCalled(t))
		defer srv.Close()

		req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads/import", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "00000000-0000-0000-0000-000000000001")

		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 400 when the import is too large", func(t *testing.T) {
		srv := newImportAdsServer(neverCalled(t))
		defer srv.Close()

		body := importAdsBody{Ads: make([]createAdBody, maxImportAds+1)}
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 400 when an ad has an invalid price", func(t *testing.T) {
		srv := newImportAdsServer(neverCalled(t))
		defer srv.Close()

		negative := -1.0
		body := importAdsBody{Ads: []createAdBody{{Title: "bike", Price: &negative}}}
		resp := postJSON(t, srv.URL+"/ads/import", body, "00000000-0000-0000-0000-000000000001")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	for name, tt := range map[string]struct {
		err  error
		want int
	}{
		"returns 422 when the idempotency key was used with another payload": {usecase.ErrIdempotencyKeyReused, http.StatusUnprocessableEntity},
		"returns 422 when the owner is unknown":                              {adsdao.ErrUnknownOwner, http.StatusUnprocessableEntity},
		"returns 500 on unexpected usecase error":                            {errors.New("db down"), http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newImportAdsServer(func(_ context.Context, _ usecase.ImportAdsRequest) ([]domain.AdID, error) {
				return nil, tt.err
			})
			defer srv.Close()

			resp := postJSON(t, srv.URL+"/ads/import", twoAds(), "00000000-0000-0000-0000-000000000001")
			defer resp.Body.Close()

			assert.Equal(t, tt.want, resp.StatusCode)
		})
	}
}
