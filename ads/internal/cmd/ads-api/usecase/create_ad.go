package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const (
	// publicationQuota is the number of ads a user can publish through CreateAdFunc per PublicationWindow.
	publicationQuota = 5
	// PublicationWindow is the rolling period the quota applies to.
	PublicationWindow = 24 * time.Hour
)

// Idempotency keys of ad creations and of bulk imports share a table: a prefix keeps them apart.
const (
	createKeyPrefix = "ad:"
	importKeyPrefix = "import:"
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
		// IdempotencyKey, when set, makes the creation safe to retry: replaying it returns the id of the ad created the first time, without creating another ad nor using more quota. It fails with ErrIdempotencyKeyReused when the key was used for a different ad.
		IdempotencyKey string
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

	if req.IdempotencyKey != "" {
		replayed, err := uc.replay(ctx, tx, req)
		if err == nil || !errors.Is(err, adsdao.ErrNotFound) {
			return replayed, err
		}
	}

	now := uc.now()

	published, err := tx.ListPublications(ctx, req.OwnerID, now.Add(-PublicationWindow))
	if err != nil {
		return 0, fmt.Errorf("unable to check quota: %w", err)
	}

	if len(published) >= publicationQuota {
		// A slot frees up when the oldest publication still counting against the quota leaves the window.
		oldestCounting := published[len(published)-publicationQuota]

		return 0, QuotaExceededError{RetryAfter: oldestCounting.Add(PublicationWindow).Sub(now)}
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

	if req.IdempotencyKey != "" {
		hash, err := hashAds([]ImportAd{{Title: req.Title, PriceCents: req.PriceCents, PhotoURL: req.PhotoURL}})
		if err != nil {
			return 0, err
		}

		batch := adsdao.ImportBatch{RequestHash: hash, AdIDs: []domain.AdID{adID}}
		if err := tx.SaveImportBatch(ctx, req.OwnerID, createKeyPrefix+req.IdempotencyKey, batch); err != nil {
			return 0, fmt.Errorf("unable to record creation: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("unable to commit ad creation: %w", err)
	}

	return adID, nil
}

// replay returns the id of the ad created under the request's idempotency key, or dao.ErrNotFound when the key is new.
func (uc createAd) replay(ctx context.Context, store adsdao.Store, req CreateAdRequest) (domain.AdID, error) {
	batch, err := store.GetImportBatch(ctx, req.OwnerID, createKeyPrefix+req.IdempotencyKey)
	if err != nil {
		return 0, fmt.Errorf("unable to get previous creation: %w", err)
	}

	hash, err := hashAds([]ImportAd{{Title: req.Title, PriceCents: req.PriceCents, PhotoURL: req.PhotoURL}})
	if err != nil {
		return 0, err
	}

	if batch.RequestHash != hash || len(batch.AdIDs) != 1 {
		return 0, ErrIdempotencyKeyReused
	}

	return batch.AdIDs[0], nil
}
