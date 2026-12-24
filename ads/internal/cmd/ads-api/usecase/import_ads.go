package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ErrIdempotencyKeyReused is returned when an idempotency key was already used for an import with a different content.
const ErrIdempotencyKeyReused sentinelError = "idempotency key already used with a different payload"

type (
	// ImportAdsFunc creates all the given ads or none of them, and returns their identifiers in the same order.
	//
	// When the request carries an IdempotencyKey, replaying it returns the identifiers of the first successful import instead of creating the ads again. It fails with ErrIdempotencyKeyReused when the key was used with another payload.
	ImportAdsFunc func(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error)

	// ImportAdsRequest describes a bulk import made on behalf of OwnerID.
	ImportAdsRequest struct {
		OwnerID        domain.UserID
		IdempotencyKey string
		Ads            []ImportAd
	}

	// ImportAd is one ad of a bulk import.
	ImportAd struct {
		Title      string
		PriceCents int64
		PhotoURL   string
	}

	importAds struct {
		adDAO adsdao.DAO
	}
)

// NewImportAdsFunc returns an ImportAdsFunc backed by the given DAO.
func NewImportAdsFunc(adDAO adsdao.DAO) ImportAdsFunc {
	return importAds{adDAO: adDAO}.importAds
}

func (uc importAds) importAds(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error) {
	hash, err := hashAds(req.Ads)
	if err != nil {
		return nil, err
	}

	if req.IdempotencyKey != "" {
		ids, err := uc.replay(ctx, req, hash)
		if err == nil || !errors.Is(err, adsdao.ErrNotFound) {
			return ids, err
		}
	}

	ids, err := uc.insert(ctx, req, hash)
	if errors.Is(err, adsdao.ErrImportExists) {
		// A concurrent request with the same key committed first.
		return uc.replay(ctx, req, hash)
	}

	return ids, err
}

// replay returns the result of the import previously recorded under the request's key, or dao.ErrNotFound.
func (uc importAds) replay(ctx context.Context, req ImportAdsRequest, hash string) ([]domain.AdID, error) {
	batch, err := uc.adDAO.GetImportBatch(ctx, req.OwnerID, importKeyPrefix+req.IdempotencyKey)
	if err != nil {
		return nil, fmt.Errorf("unable to get import batch: %w", err)
	}

	if batch.RequestHash != hash {
		return nil, ErrIdempotencyKeyReused
	}

	return batch.AdIDs, nil
}

// insert creates every ad and records the batch in a single transaction.
func (uc importAds) insert(ctx context.Context, req ImportAdsRequest, hash string) ([]domain.AdID, error) {
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("unable to begin import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	ids := make([]domain.AdID, 0, len(req.Ads))

	for _, item := range req.Ads {
		id, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
			Title:      item.Title,
			PriceCents: item.PriceCents,
			PhotoURL:   item.PhotoURL,
			OwnerID:    req.OwnerID,
		})
		if err != nil {
			return nil, fmt.Errorf("unable to import ad %q: %w", item.Title, err)
		}

		ids = append(ids, id)
	}

	if req.IdempotencyKey != "" {
		batch := adsdao.ImportBatch{RequestHash: hash, AdIDs: ids}
		if err := tx.SaveImportBatch(ctx, req.OwnerID, importKeyPrefix+req.IdempotencyKey, batch); err != nil {
			return nil, fmt.Errorf("unable to record import: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("unable to commit import: %w", err)
	}

	return ids, nil
}

func hashAds(ads []ImportAd) (string, error) {
	raw, err := json.Marshal(ads)
	if err != nil {
		return "", fmt.Errorf("unable to fingerprint import: %w", err)
	}

	sum := sha256.Sum256(raw)

	return hex.EncodeToString(sum[:]), nil
}
