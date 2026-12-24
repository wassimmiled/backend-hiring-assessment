package dao

import (
	"context"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Store reads and writes ads. It is implemented both by the DAO, where every call is its own transaction, and by a Tx opened from it.
type Store interface {
	// CreateAd inserts an ad and returns its generated identifier.
	CreateAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error)
	// GetAdByID returns a single ad, or ErrNotFound.
	GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error)
	// SearchAds returns the ads matching the filters, in the requested order.
	SearchAds(ctx context.Context, req SearchAdsRequest) ([]domain.Ad, error)
	// LockPublications serializes, until the end of the surrounding transaction, the callers publishing ads for owner. It must be called on a Tx.
	LockPublications(ctx context.Context, owner domain.UserID) error
	// ListPublications returns, oldest first, the moments owner published an ad since the given time.
	ListPublications(ctx context.Context, owner domain.UserID, since time.Time) ([]time.Time, error)
	// RecordPublication logs that owner just published an ad.
	RecordPublication(ctx context.Context, owner domain.UserID) error
	// GetImportBatch returns the result of a previous bulk import made by owner with the given idempotency key, or ErrNotFound.
	GetImportBatch(ctx context.Context, owner domain.UserID, key string) (ImportBatch, error)
	// SaveImportBatch records the result of a bulk import. It returns ErrImportExists when the key was already used by owner, including by a concurrent transaction.
	SaveImportBatch(ctx context.Context, owner domain.UserID, key string, batch ImportBatch) error
	// UpdateAd changes the given fields of an ad owned by owner and returns the ad as updated, or returns ErrNotFound when no such ad exists. An ad belonging to someone else is reported as not found.
	UpdateAd(ctx context.Context, id domain.AdID, owner domain.UserID, req UpdateAdRequest) (domain.Ad, error)
	// DeleteAd removes an ad owned by owner, or returns ErrNotFound when no such ad exists. An ad belonging to someone else is reported as not found.
	DeleteAd(ctx context.Context, id domain.AdID, owner domain.UserID) error
}

// DAO stores and retrieves ads.
type DAO interface {
	Store
	// Begin opens a transaction. Every call made on the returned Tx is part of it, and the caller must end it with Commit or Rollback.
	Begin(ctx context.Context) (Tx, error)
}

// Tx is a Store scoped to an opened transaction.
type Tx interface {
	Store
	// Commit applies every change made through the transaction.
	Commit() error
	// Rollback discards every change made through the transaction. Calling it on an already committed transaction does nothing, so `defer func() { _ = tx.Rollback() }()` is a safe guard.
	Rollback() error
}

// SearchAdsRequest describes an ad search. Nil pointers and empty strings mean "no filter on this field".
type SearchAdsRequest struct {
	OwnerID       domain.UserID
	MinPriceCents int64
	MaxPriceCents int64
	Title         string
	// Limit caps the number of ads returned. 0 means no limit.
	Limit int
	// Sort is the order of the result. Empty means domain.SortNewest.
	Sort domain.SortOrder
	// After, when set, returns only the ads listed after this position.
	After *domain.AdCursor
}

// UpdateAdRequest carries the fields to change: nil fields are left as they are.
type UpdateAdRequest struct {
	Title      *string
	PriceCents *int64
	PhotoURL   *string
}

// ImportBatch is the recorded result of a bulk import.
type ImportBatch struct {
	// RequestHash fingerprints the imported payload, to detect a key reused with different content.
	RequestHash string
	// AdIDs are the identifiers of the created ads, in payload order.
	AdIDs []domain.AdID
}

// CreateAdRequest carries the data needed to create an ad.
type CreateAdRequest struct {
	Title      string
	PriceCents int64
	PhotoURL   string
	OwnerID    domain.UserID
}

const (
	// ErrNotFound is returned when no ad matches the requested identifier.
	ErrNotFound sentinelError = "ad not found"
	// ErrImportExists is returned when an idempotency key was already used for a bulk import.
	ErrImportExists sentinelError = "import already exists"
	// ErrUnknownOwner is returned when an ad references a user that does not exist.
	ErrUnknownOwner sentinelError = "unknown owner"
)

type sentinelError string

// Error implements the error interface.
func (e sentinelError) Error() string { return string(e) }
