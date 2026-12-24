package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

var errDB = errors.New("db down")

// A failure at any step of a transaction must surface, and must never be mistaken for success.
func TestCreateAdReportsEveryFailedStep(t *testing.T) {
	ctx := context.Background()
	req := usecase.CreateAdRequest{Title: "t", PriceCents: 1, PhotoURL: "https://example.com/a.jpg", OwnerID: "user-1", IdempotencyKey: "k"}
	owner := domain.UserID("user-1")

	steps := []struct {
		name  string
		setup func(m *mockdao.Mock)
	}{
		{"begin", func(m *mockdao.Mock) { m.On("Begin", ctx).Return(errDB) }},
		{"lock", func(m *mockdao.Mock) {
			m.On("Begin", ctx).Return(nil)
			m.On("Rollback").Return(nil)
			m.On("LockPublications", ctx, owner).Return(errDB)
		}},
		{"idempotency lookup", func(m *mockdao.Mock) {
			m.On("Begin", ctx).Return(nil)
			m.On("Rollback").Return(nil)
			m.On("LockPublications", ctx, owner).Return(nil)
			m.On("GetImportBatch", ctx, owner, "ad:k").Return(adsdao.ImportBatch{}, errDB)
		}},
		{"record publication", func(m *mockdao.Mock) {
			expectCreated(ctx, m, owner)
			m.On("RecordPublication", ctx, owner).Return(errDB)
		}},
		{"save idempotency key", func(m *mockdao.Mock) {
			expectCreated(ctx, m, owner)
			m.On("RecordPublication", ctx, owner).Return(nil)
			m.On("SaveImportBatch", ctx, owner, "ad:k", mock.Anything).Return(errDB)
		}},
		{"commit", func(m *mockdao.Mock) {
			expectCreated(ctx, m, owner)
			m.On("RecordPublication", ctx, owner).Return(nil)
			m.On("SaveImportBatch", ctx, owner, "ad:k", mock.Anything).Return(nil)
			m.On("Commit").Return(errDB)
		}},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			m := mockdao.New(t)
			step.setup(m)

			_, err := usecase.NewCreateAdFunc(m)(ctx, req)

			assert.ErrorIs(t, err, errDB)
		})
	}
}

// expectCreated sets up a transaction that gets as far as inserting the ad.
func expectCreated(ctx context.Context, m *mockdao.Mock, owner domain.UserID) {
	m.On("Begin", ctx).Return(nil)
	m.On("Rollback").Return(nil)
	m.On("LockPublications", ctx, owner).Return(nil)
	m.On("GetImportBatch", ctx, owner, "ad:k").Return(adsdao.ImportBatch{}, adsdao.ErrNotFound)
	m.On("ListPublications", ctx, owner, mock.Anything).Return(nil, nil)
	m.On("CreateAd", ctx, mock.Anything).Return(domain.AdID(7), nil)
}

func TestImportAdsReportsAFailedBeginOrCommit(t *testing.T) {
	ctx := context.Background()
	req := usecase.ImportAdsRequest{OwnerID: "user-1", Ads: []usecase.ImportAd{{Title: "t", PriceCents: 1, PhotoURL: "u"}}}

	t.Run("begin", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("Begin", ctx).Return(errDB)

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, errDB)
	})

	t.Run("commit", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("CreateAd", ctx, mock.Anything).Return(domain.AdID(1), nil)
		m.On("Commit").Return(errDB)

		_, err := usecase.NewImportAdsFunc(m)(ctx, req)

		assert.ErrorIs(t, err, errDB)
	})

	t.Run("recording the key", func(t *testing.T) {
		m := mockdao.New(t)
		keyed := req
		keyed.IdempotencyKey = "k"
		m.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k").Return(adsdao.ImportBatch{}, adsdao.ErrNotFound)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("CreateAd", ctx, mock.Anything).Return(domain.AdID(1), nil)
		m.On("SaveImportBatch", ctx, domain.UserID("user-1"), "import:k", mock.Anything).Return(errDB)

		_, err := usecase.NewImportAdsFunc(m)(ctx, keyed)

		assert.ErrorIs(t, err, errDB)
	})

	t.Run("looking the key up", func(t *testing.T) {
		m := mockdao.New(t)
		keyed := req
		keyed.IdempotencyKey = "k"
		m.On("GetImportBatch", ctx, domain.UserID("user-1"), "import:k").Return(adsdao.ImportBatch{}, errDB)

		_, err := usecase.NewImportAdsFunc(m)(ctx, keyed)

		assert.ErrorIs(t, err, errDB)
	})
}

func TestQuotaExceededErrorMessage(t *testing.T) {
	err := usecase.QuotaExceededError{RetryAfter: 90 * 1e9}

	assert.ErrorIs(t, err, usecase.ErrQuotaExceeded)
	assert.Contains(t, err.Error(), "retry in 1m30s")
	assert.NotErrorIs(t, err, adsdao.ErrNotFound)
}
