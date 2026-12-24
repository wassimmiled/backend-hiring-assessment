package mock

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// Mock is a testify-based implementation of dao.DAO.
type Mock struct {
	mock.Mock
}

// New returns a mock bound to the given test. Every expectation set on it is verified when the test finishes.
func New(t *testing.T) *Mock {
	t.Helper()

	m := &Mock{}
	m.Test(t)
	t.Cleanup(func() { m.AssertExpectations(t) })

	return m
}

// SearchAds returns the ads and the error set on the mock.
func (m *Mock) SearchAds(ctx context.Context, req adsdao.SearchAdsRequest) ([]domain.Ad, error) {
	args := m.Called(ctx, req)

	ads, _ := args.Get(0).([]domain.Ad)

	return ads, args.Error(1)
}

// GetAdByID returns the ad and the error set on the mock.
func (m *Mock) GetAdByID(ctx context.Context, id domain.AdID) (domain.Ad, error) {
	args := m.Called(ctx, id)

	ad, _ := args.Get(0).(domain.Ad)

	return ad, args.Error(1)
}

// CreateAd returns the ad and the error set on the mock.
func (m *Mock) CreateAd(ctx context.Context, req adsdao.CreateAdRequest) (domain.AdID, error) {
	args := m.Called(ctx, req)

	adID, _ := args.Get(0).(domain.AdID)

	return adID, args.Error(1)
}

// LockPublications returns the error set on the mock.
func (m *Mock) LockPublications(ctx context.Context, owner domain.UserID) error {
	return m.Called(ctx, owner).Error(0)
}

// ListPublications returns the times and the error set on the mock.
func (m *Mock) ListPublications(ctx context.Context, owner domain.UserID, since time.Time) ([]time.Time, error) {
	args := m.Called(ctx, owner, since)

	published, _ := args.Get(0).([]time.Time)

	return published, args.Error(1)
}

// RecordPublication returns the error set on the mock.
func (m *Mock) RecordPublication(ctx context.Context, owner domain.UserID) error {
	return m.Called(ctx, owner).Error(0)
}

// GetImportBatch returns the batch and the error set on the mock.
func (m *Mock) GetImportBatch(ctx context.Context, owner domain.UserID, key string) (adsdao.ImportBatch, error) {
	args := m.Called(ctx, owner, key)

	batch, _ := args.Get(0).(adsdao.ImportBatch)

	return batch, args.Error(1)
}

// SaveImportBatch returns the error set on the mock.
func (m *Mock) SaveImportBatch(ctx context.Context, owner domain.UserID, key string, batch adsdao.ImportBatch) error {
	return m.Called(ctx, owner, key, batch).Error(0)
}

// UpdateAd returns the ad and the error set on the mock.
func (m *Mock) UpdateAd(ctx context.Context, id domain.AdID, owner domain.UserID, req adsdao.UpdateAdRequest) (domain.Ad, error) {
	args := m.Called(ctx, id, owner, req)

	ad, _ := args.Get(0).(domain.Ad)

	return ad, args.Error(1)
}

// DeleteAd returns the error set on the mock.
func (m *Mock) DeleteAd(ctx context.Context, id domain.AdID, owner domain.UserID) error {
	return m.Called(ctx, id, owner).Error(0)
}

// Begin returns the mock itself as the transaction, so expectations stay set on a single object, and the error set on the mock.
func (m *Mock) Begin(ctx context.Context) (adsdao.Tx, error) {
	args := m.Called(ctx)

	if err := args.Error(0); err != nil {
		return nil, err
	}

	return m, nil
}

// Commit returns the error set on the mock.
func (m *Mock) Commit() error {
	return m.Called().Error(0)
}

// Rollback returns the error set on the mock.
func (m *Mock) Rollback() error {
	return m.Called().Error(0)
}
