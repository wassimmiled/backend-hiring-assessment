package usecase

import (
	"context"
	"fmt"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const (
	// publicationQuota is the number of ads a user can publish through CreateAdFunc per publicationWindow.
	publicationQuota = 5
	// publicationWindow is the rolling period the quota applies to.
	publicationWindow = 24 * time.Hour
)

// ErrQuotaExceeded is returned, wrapped in a QuotaExceededError, when a user published too many ads recently.
const ErrQuotaExceeded sentinelError = "publication quota exceeded"

// QuotaExceededError tells when the user will be able to publish again.
type QuotaExceededError struct {
	RetryAfter time.Duration
}

// Error implements the error interface.
func (e QuotaExceededError) Error() string {
	return fmt.Sprintf("%s: retry in %s", ErrQuotaExceeded, e.RetryAfter.Round(time.Second))
}

// Is makes errors.Is(err, ErrQuotaExceeded) work.
func (e QuotaExceededError) Is(target error) bool { return target == ErrQuotaExceeded }

type (
	// CreateAdFunc creates an ad owned by the calling user. A user can publish at most 5 ads per rolling 24 hours: beyond that it fails with a QuotaExceededError. Bulk imports are not subject to this quota.
	CreateAdFunc func(ctx context.Context, req CreateAdRequest) (domain.AdID, error)

	// CreateAdRequest describes the ad to create. OwnerID is the authenticated user: a caller can never create an ad on behalf of someone else.
	CreateAdRequest struct {
		Title      string
		PriceCents int64
		PhotoURL   string
		OwnerID    domain.UserID
	}

	createAd struct {
		adDAO adsdao.DAO
		now   func() time.Time
	}
)

// NewCreateAdFunc returns a CreateAdFunc backed by the given DAO.
func NewCreateAdFunc(adDAO adsdao.DAO) CreateAdFunc {
	return createAd{adDAO: adDAO, now: time.Now}.createAd
}

func (uc createAd) createAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error) {
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("unable to begin ad creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// The lock makes check-then-insert atomic per user: concurrent requests cannot all slip under the quota.
	if err := tx.LockPublications(ctx, req.OwnerID); err != nil {
		return 0, fmt.Errorf("unable to check quota: %w", err)
	}

	now := uc.now()

	published, err := tx.ListPublications(ctx, req.OwnerID, now.Add(-publicationWindow))
	if err != nil {
		return 0, fmt.Errorf("unable to check quota: %w", err)
	}

	if len(published) >= publicationQuota {
		// A slot frees up when the oldest publication still counting against the quota leaves the window.
		oldestCounting := published[len(published)-publicationQuota]

		return 0, QuotaExceededError{RetryAfter: oldestCounting.Add(publicationWindow).Sub(now)}
	}

	adID, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
		Title:      req.Title,
		PriceCents: req.PriceCents,
		PhotoURL:   req.PhotoURL,
		OwnerID:    req.OwnerID,
	})
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	if err := tx.RecordPublication(ctx, req.OwnerID); err != nil {
		return 0, fmt.Errorf("unable to record publication: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("unable to commit ad creation: %w", err)
	}

	return adID, nil
}
