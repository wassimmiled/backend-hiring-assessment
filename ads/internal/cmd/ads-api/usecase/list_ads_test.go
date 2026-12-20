package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestListAds(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)

	adsN := func(n int) []domain.Ad {
		out := make([]domain.Ad, n)
		for i := range out {
			out[i] = domain.Ad{ID: domain.AdID(100 - i), CreatedAt: now.Add(-time.Duration(i) * time.Minute)}
		}

		return out
	}

	t.Run("returns the matching ads and no cursor on the last page", func(t *testing.T) {
		m := mock.New(t)
		want := []domain.Ad{
			{ID: 1, Title: "bike", Price: 5000, UserID: "user-1"},
			{ID: 2, Title: "scooter", Price: 12000, UserID: "user-2"},
		}
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Title: "bike", Limit: usecase.DefaultListLimit + 1}).Return(want, nil)

		got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Title: "bike"})

		require.NoError(t, err)
		assert.Equal(t, want, got.Ads)
		assert.Nil(t, got.Next)
	})

	t.Run("returns no ads when none match", func(t *testing.T) {
		m := mock.New(t)
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Title: "ufo", Limit: usecase.DefaultListLimit + 1}).Return(nil, nil)

		got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Title: "ufo"})

		require.NoError(t, err)
		assert.Empty(t, got.Ads)
		assert.Nil(t, got.Next)
	})

	t.Run("returns a cursor on the last returned ad when more ads exist", func(t *testing.T) {
		m := mock.New(t)
		all := adsN(4)
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: 4}).Return(all, nil)

		got, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Limit: 3})

		require.NoError(t, err)
		assert.Equal(t, all[:3], got.Ads)
		assert.Equal(t, &domain.AdCursor{CreatedAt: all[2].CreatedAt, ID: all[2].ID}, got.Next)
	})

	t.Run("forwards the cursor", func(t *testing.T) {
		m := mock.New(t)
		after := &domain.AdCursor{CreatedAt: now, ID: 9}
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: usecase.DefaultListLimit + 1, After: after}).Return(nil, nil)

		_, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{After: after})

		require.NoError(t, err)
	})

	t.Run("caps the page size", func(t *testing.T) {
		m := mock.New(t)
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: usecase.MaxListLimit + 1}).Return(nil, nil)

		_, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{Limit: 10_000})

		require.NoError(t, err)
	})

	t.Run("wraps DAO errors", func(t *testing.T) {
		m := mock.New(t)
		dbErr := errors.New("connection reset")
		m.On("SearchAds", ctx, adsdao.SearchAdsRequest{Limit: usecase.DefaultListLimit + 1}).Return(nil, dbErr)

		_, err := usecase.NewListAdsFunc(m)(ctx, usecase.ListAdsRequest{})

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
	})
}
