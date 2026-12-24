package usecase

import (
	"context"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

type (
	// UpdateAdFunc changes some fields of an ad owned by the requester and returns the ad as updated. It fails with dao.ErrNotFound when the ad does not exist or belongs to someone else.
	UpdateAdFunc func(ctx context.Context, req UpdateAdRequest) (domain.Ad, error)

	// UpdateAdRequest describes a partial update: nil fields are left unchanged.
	UpdateAdRequest struct {
		ID         domain.AdID
		OwnerID    domain.UserID
		Title      *string
		PriceCents *int64
		PhotoURL   *string
	}

	updateAd struct {
		adDAO adsdao.DAO
	}
)

// NewUpdateAdFunc returns an UpdateAdFunc backed by the given DAO.
func NewUpdateAdFunc(adDAO adsdao.DAO) UpdateAdFunc {
	return updateAd{adDAO: adDAO}.updateAd
}

func (uc updateAd) updateAd(ctx context.Context, req UpdateAdRequest) (domain.Ad, error) {
	updated, err := uc.adDAO.UpdateAd(ctx, req.ID, req.OwnerID, adsdao.UpdateAdRequest{
		Title:      req.Title,
		PriceCents: req.PriceCents,
		PhotoURL:   req.PhotoURL,
	})
	if err != nil {
		return domain.Ad{}, fmt.Errorf("unable to update ad %s: %w", req.ID, err)
	}

	return updated, nil
}
