package usecase

import (
	"context"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ErrForbidden is returned when a user tries to act on an ad they do not own.
const ErrForbidden sentinelError = "forbidden"

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }

type (
	// DeleteAdFunc deletes an ad on behalf of requesterID. It fails with dao.ErrNotFound when the ad does not exist and with ErrForbidden when requesterID is not its owner.
	DeleteAdFunc func(ctx context.Context, id domain.AdID, requesterID domain.UserID) error

	deleteAd struct {
		adDAO adsdao.DAO
	}
)

// NewDeleteAdFunc returns a DeleteAdFunc backed by the given DAO.
func NewDeleteAdFunc(adDAO adsdao.DAO) DeleteAdFunc {
	return deleteAd{adDAO: adDAO}.deleteAd
}

func (uc deleteAd) deleteAd(ctx context.Context, id domain.AdID, requesterID domain.UserID) error {
	found, err := uc.adDAO.GetAdByID(ctx, id)
	if err != nil {
		return fmt.Errorf("unable to get ad %s: %w", id, err)
	}

	if found.UserID != requesterID {
		return fmt.Errorf("unable to delete ad %s: %w", id, ErrForbidden)
	}

	if err := uc.adDAO.DeleteAd(ctx, id); err != nil {
		return fmt.Errorf("unable to delete ad %s: %w", id, err)
	}

	return nil
}
