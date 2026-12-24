package http

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

const user = "00000000-0000-0000-0000-000000000001"

func TestAnIdempotencyKeyThatIsTooLongIsRefused(t *testing.T) {
	srv := newCreateAdServer(func(context.Context, usecase.CreateAdRequest) (domain.AdID, error) {
		t.Fatal("usecase should not be called")
		return 0, nil
	})
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/ads", strings.NewReader(`{"title":"t","price_cents":1,"photo_url":"https://example.com/a.jpg"}`))
	require.NoError(t, err)
	req.Header.Set("Authorization", user)
	req.Header.Set("Idempotency-Key", strings.Repeat("k", maxIdempotencyKeyLength+1))

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestImportRefusesAnInvalidAd(t *testing.T) {
	srv := newImportAdsServer(neverCalled(t))
	defer srv.Close()

	body := importAdsBody{Ads: []createAdBody{{Title: "", PriceCents: 1, PhotoURL: "https://example.com/a.jpg"}}}
	resp := postJSON(t, srv.URL+"/ads/import", body, user)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestUpdateRefusesPricesThatDisagree(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("PATCH /ads/{adID}", middleware.RequireAuth(handlerUpdateAd(func(context.Context, usecase.UpdateAdRequest) (domain.Ad, error) {
		t.Fatal("usecase should not be called")
		return domain.Ad{}, nil
	})))

	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp := patch(t, srv, "/ads/1", user, map[string]any{"price": 10, "price_cents": 999})
	defer resp.Body.Close()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestACursorThatIsNotBase64IsRefused(t *testing.T) {
	_, err := decodeCursor("***", domain.SortNewest)

	assert.Error(t, err)
}

func TestAResponseThatCannotBeEncodedIsAServerError(t *testing.T) {
	rec := httptest.NewRecorder()

	writeCacheableJSON(rec, httptest.NewRequest(http.MethodGet, "/", nil), math.NaN())

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
}
