package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func newListAdsServer(fn usecase.ListAdsFunc) *httptest.Server {
	mux := http.NewServeMux()
	mux.Handle("GET /ads", handlerListAds(fn))
	return httptest.NewServer(mux)
}

func TestHandlerListAds(t *testing.T) {
	createdAt := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)

	t.Run("returns 200 with ads JSON on success", func(t *testing.T) {
		ads := []domain.Ad{
			{ID: 1, Title: "bike", Price: 5000, PhotoURL: "https://example.com/bike.jpg", UserID: "user-1", CreatedAt: createdAt},
			{ID: 2, Title: "scooter", Price: 12000, PhotoURL: "https://example.com/scooter.jpg", UserID: "user-2", CreatedAt: createdAt},
		}
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{Ads: ads}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "application/json", resp.Header.Get("Content-Type"))

		var got listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		require.Len(t, got.Ads, 2)
		assert.Equal(t, int64(1), got.Ads[0].ID)
		assert.Equal(t, "bike", got.Ads[0].Title)
		assert.Equal(t, int64(5000), got.Ads[0].PriceCents)
		assert.Equal(t, int64(2), got.Ads[1].ID)
	})

	t.Run("returns 200 with empty ads array when no results", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)

		var got listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Empty(t, got.Ads)
	})

	t.Run("forwards query params to the usecase", func(t *testing.T) {
		var received usecase.ListAdsRequest
		srv := newListAdsServer(func(_ context.Context, req usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			received = req
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?title=bike&user_id=user-3&min_price_cents=1000&max_price_cents=50000")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Equal(t, "bike", received.Title)
		assert.Equal(t, domain.UserID("user-3"), received.OwnerID)
		assert.Equal(t, int64(1000), received.MinPriceCents)
		assert.Equal(t, int64(50000), received.MaxPriceCents)
	})

	t.Run("returns 400 when min_price_cents is not a number", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			t.Fatal("usecase should not be called")
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?min_price_cents=not-a-number")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 400 when max_price_cents is not a number", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			t.Fatal("usecase should not be called")
			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?max_price_cents=abc")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	})

	t.Run("returns 500 when the usecase errors", func(t *testing.T) {
		srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{}, errors.New("db down")
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads")
		require.NoError(t, err)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	})

	t.Run("returns next_cursor and accepts it back with limit", func(t *testing.T) {
		var received []usecase.ListAdsRequest
		next := domain.AdCursor{CreatedAt: createdAt, ID: 42}
		srv := newListAdsServer(func(_ context.Context, req usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			received = append(received, req)
			if req.After == nil {
				return usecase.ListAdsResult{Ads: []domain.Ad{{ID: 43, CreatedAt: createdAt}}, Next: &next}, nil
			}

			return usecase.ListAdsResult{}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?limit=1")
		require.NoError(t, err)
		defer resp.Body.Close()

		var first listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&first))
		require.NotEmpty(t, first.NextCursor)

		resp2, err := http.Get(srv.URL + "/ads?limit=1&cursor=" + first.NextCursor)
		require.NoError(t, err)
		defer resp2.Body.Close()

		require.Len(t, received, 2)
		assert.Equal(t, 1, received[0].Limit)
		assert.Equal(t, &next, received[1].After)

		var last listAdsResponse
		require.NoError(t, json.NewDecoder(resp2.Body).Decode(&last))
		assert.Empty(t, last.NextCursor)
	})

	t.Run("a cursor is only valid for the sort order it was made for", func(t *testing.T) {
		next := domain.AdCursor{CreatedAt: createdAt, PriceCents: 500, ID: 42}
		srv := newListAdsServer(func(_ context.Context, req usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
			return usecase.ListAdsResult{Ads: []domain.Ad{{ID: 43}}, Next: &next}, nil
		})
		defer srv.Close()

		resp, err := http.Get(srv.URL + "/ads?sort=price_asc")
		require.NoError(t, err)
		defer resp.Body.Close()

		var first listAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&first))

		same, err := http.Get(srv.URL + "/ads?sort=price_asc&cursor=" + first.NextCursor)
		require.NoError(t, err)
		defer same.Body.Close()
		assert.Equal(t, http.StatusOK, same.StatusCode)

		other, err := http.Get(srv.URL + "/ads?sort=price_desc&cursor=" + first.NextCursor)
		require.NoError(t, err)
		defer other.Body.Close()
		assert.Equal(t, http.StatusBadRequest, other.StatusCode)
	})

	for _, query := range []string{"limit=0", "limit=-1", "limit=abc", "cursor=not-a-cursor", "sort=title"} {
		t.Run("returns 400 on invalid "+query, func(t *testing.T) {
			srv := newListAdsServer(func(_ context.Context, _ usecase.ListAdsRequest) (usecase.ListAdsResult, error) {
				t.Fatal("usecase should not be called")
				return usecase.ListAdsResult{}, nil
			})
			defer srv.Close()

			resp, err := http.Get(srv.URL + "/ads?" + query)
			require.NoError(t, err)
			defer resp.Body.Close()

			assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
		})
	}
}
