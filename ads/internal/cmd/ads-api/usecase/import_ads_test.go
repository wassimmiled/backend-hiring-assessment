package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestImportAds(t *testing.T) {
	ctx := context.Background()

	ads := []usecase.ImportAd{
		{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
		{Title: "scooter", PriceCents: 8000, PhotoURL: "https://example.com/scooter.jpg"},
	}
	req := usecase.ImportAdsRequest{OwnerID: "user-1", Ads: ads}
	keyed := usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "k1", Ads: ads}

	daoReq := func(a usecase.ImportAd) adsdao.CreateAdRequest {
		return adsdao.CreateAdRequest{Title: a.Title, PriceCents: a.PriceCents, PhotoURL: a.PhotoURL, OwnerID: "user-1"}
	}
	expectCreates := func(m *mockdao.Mock) {
		m.On("Begin", ctx).Return(nil)
		m.On("CreateAd", ctx, daoReq(ads[0])).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, daoReq(ads[1])).Return(domain.AdID(11), nil)
	}

	t.Run("creates every ad in one transaction", func(t *testing.T) {
		m := mockdao.New(t)
		expectCreates(m)
		m.On("Commit").Return(nil)
		m.On("Rollback").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("rolls back and creates nothing when an ad fails", func(t *testing.T) {
		m := mockdao.New(t)
		boom := errors.New("db down")
		m.On("Begin", ctx).Return(nil)
		m.On("CreateAd", ctx, daoReq(ads[0])).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, daoReq(ads[1])).Return(domain.AdID(0), boom)
		m.On("Rollback").Return(nil)

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, boom)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("records the batch when an idempotency key is given", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").Return(adsdao.ImportBatch{}, adsdao.ErrNotFound)
		expectCreates(m)
		m.On("SaveImportBatch", ctx, domain.UserID("user-1"), "import:k1", mock.MatchedBy(func(b adsdao.ImportBatch) bool {
			return b.RequestHash != "" && len(b.AdIDs) == 2
		})).Return(nil)
		m.On("Commit").Return(nil)
		m.On("Rollback").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, keyed)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("replays the first result without creating anything", func(t *testing.T) {
		first := mockdao.New(t)
		var saved adsdao.ImportBatch
		first.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").Return(adsdao.ImportBatch{}, adsdao.ErrNotFound)
		expectCreates(first)
		first.On("SaveImportBatch", ctx, domain.UserID("user-1"), "import:k1", mock.Anything).
			Run(func(args mock.Arguments) { saved = args.Get(3).(adsdao.ImportBatch) }).Return(nil)
		first.On("Commit").Return(nil)
		first.On("Rollback").Return(nil)
		_, err := usecase.NewImportAdsFunc(first)(ctx, keyed)
		require.NoError(t, err)

		replay := mockdao.New(t)
		replay.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").Return(saved, nil)

		got, err := usecase.NewImportAdsFunc(replay)(ctx, keyed)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
		replay.AssertNotCalled(t, "Begin", mock.Anything)
	})

	t.Run("rejects a key reused with another payload", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").
			Return(adsdao.ImportBatch{RequestHash: "something else", AdIDs: []domain.AdID{1}}, nil)

		_, err := usecase.NewImportAdsFunc(m)(ctx, keyed)

		assert.ErrorIs(t, err, usecase.ErrIdempotencyKeyReused)
	})

	t.Run("returns the winner's result when a concurrent import with the same key committed first", func(t *testing.T) {
		// Learn the fingerprint the usecase computes for this payload.
		probe := mockdao.New(t)
		var saved adsdao.ImportBatch
		probe.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").Return(adsdao.ImportBatch{}, adsdao.ErrNotFound)
		expectCreates(probe)
		probe.On("SaveImportBatch", ctx, domain.UserID("user-1"), "import:k1", mock.Anything).
			Run(func(args mock.Arguments) { saved = args.Get(3).(adsdao.ImportBatch) }).Return(nil)
		probe.On("Commit").Return(nil)
		probe.On("Rollback").Return(nil)
		_, err := usecase.NewImportAdsFunc(probe)(ctx, keyed)
		require.NoError(t, err)

		saved.AdIDs = []domain.AdID{20, 21}

		m := mockdao.New(t)
		m.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").Return(adsdao.ImportBatch{}, adsdao.ErrNotFound).Once()
		expectCreates(m)
		m.On("SaveImportBatch", ctx, domain.UserID("user-1"), "import:k1", mock.Anything).Return(adsdao.ErrImportExists)
		m.On("Rollback").Return(nil)
		m.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k1").Return(saved, nil).Once()

		got, err := usecase.NewImportAdsFunc(m)(ctx, keyed)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{20, 21}, got)
		m.AssertNotCalled(t, "Commit")
	})
}
