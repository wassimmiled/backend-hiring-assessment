package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	mockdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestUpdateAd(t *testing.T) {
	ctx := context.Background()
	title, price := "new title", int64(999)
	req := usecase.UpdateAdRequest{ID: 42, OwnerID: "user-1", Title: &title, PriceCents: &price}
	daoReq := adsdao.UpdateAdRequest{Title: &title, PriceCents: &price}

	t.Run("returns the updated ad", func(t *testing.T) {
		m := mockdao.New(t)
		want := domain.Ad{ID: 42, Title: title, Price: price, UserID: "user-1"}
		m.On("UpdateAd", ctx, domain.AdID(42), domain.UserID("user-1"), daoReq).Return(want, nil)

		got, err := usecase.NewUpdateAdFunc(m)(ctx, req)

		require.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("not found, or not owned", func(t *testing.T) {
		m := mockdao.New(t)
		m.On("UpdateAd", ctx, domain.AdID(42), domain.UserID("user-1"), daoReq).Return(domain.Ad{}, adsdao.ErrNotFound)

		_, err := usecase.NewUpdateAdFunc(m)(ctx, req)

		assert.ErrorIs(t, err, adsdao.ErrNotFound)
	})

	t.Run("error from dao", func(t *testing.T) {
		m := mockdao.New(t)
		dbErr := errors.New("connection reset")
		m.On("UpdateAd", ctx, domain.AdID(42), domain.UserID("user-1"), daoReq).Return(domain.Ad{}, dbErr)

		_, err := usecase.NewUpdateAdFunc(m)(ctx, req)

		assert.ErrorIs(t, err, dbErr)
	})
}
