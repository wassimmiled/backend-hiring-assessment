package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestCreateAd(t *testing.T) {
	ctx := context.Background()

	ucReq := usecase.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}
	daoReq := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	// expectQuotaCheck sets up a transaction in which the user already published at the given times.
	expectQuotaCheck := func(m *mockdao.Mock, published []time.Time) {
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("LockPublications", ctx, domain.UserID("user-1")).Return(nil)
		m.On("ListPublications", ctx, domain.UserID("user-1"), mock.Anything).Return(published, nil)
	}

	t.Run("nominal", func(t *testing.T) {
		m := mockdao.New(t)
		expectQuotaCheck(m, make([]time.Time, 4))
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("RecordPublication", ctx, domain.UserID("user-1")).Return(nil)
		m.On("Commit").Return(nil)

		got, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.NoError(t, err)
		assert.Equal(t, domain.AdID(7), got)
	})

	t.Run("only looks at the last 24 hours", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("LockPublications", ctx, domain.UserID("user-1")).Return(nil)
		m.On("ListPublications", ctx, domain.UserID("user-1"), mock.MatchedBy(func(since time.Time) bool {
			return time.Since(since.Add(24*time.Hour)) < time.Second
		})).Return([]time.Time(nil), nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("RecordPublication", ctx, domain.UserID("user-1")).Return(nil)
		m.On("Commit").Return(nil)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.NoError(t, err)
	})

	t.Run("rejects the sixth ad and tells when a slot frees up", func(t *testing.T) {
		m := mockdao.New(t)
		start := time.Now().Add(-10 * time.Hour)
		var published []time.Time
		for i := range 5 {
			published = append(published, start.Add(time.Duration(i)*time.Minute))
		}
		expectQuotaCheck(m, published)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.ErrorIs(t, err, usecase.ErrQuotaExceeded)
		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		assert.InDelta(t, (14 * time.Hour).Seconds(), quotaErr.RetryAfter.Seconds(), 5)
		m.AssertNotCalled(t, "CreateAd", mock.Anything, mock.Anything)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("error from dao on create rolls back", func(t *testing.T) {
		m := mockdao.New(t)
		dbErr := errors.New("connection reset")
		expectQuotaCheck(m, nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(0), dbErr)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		require.Error(t, err)
		assert.ErrorIs(t, err, dbErr)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("error while checking the quota", func(t *testing.T) {
		m := mockdao.New(t)
		dbErr := errors.New("connection reset")
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("LockPublications", ctx, domain.UserID("user-1")).Return(nil)
		m.On("ListPublications", ctx, domain.UserID("user-1"), mock.Anything).Return(nil, dbErr)

		_, err := usecase.NewCreateAdFunc(m)(ctx, ucReq)

		assert.ErrorIs(t, err, dbErr)
	})
}
