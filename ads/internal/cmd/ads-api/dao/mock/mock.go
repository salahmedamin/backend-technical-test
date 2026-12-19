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

// DeleteAd returns the error set on the mock.
func (m *Mock) DeleteAd(ctx context.Context, id domain.AdID) error {
	return m.Called(ctx, id).Error(0)
}

// Begin returns the mock itself as the transaction, so expectations stay set on a single object, and the error set on the mock.
func (m *Mock) Begin(ctx context.Context) (adsdao.Tx, error) {
	args := m.Called(ctx)

	if err := args.Error(0); err != nil {
		return nil, err
	}

	return m, nil
}

// ClaimImport returns the result and the error set on the mock.
func (m *Mock) ClaimImport(ctx context.Context, key adsdao.ImportKey, fingerprint string) (bool, error) {
	args := m.Called(ctx, key, fingerprint)

	return args.Bool(0), args.Error(1)
}

// GetImport returns the import and the error set on the mock.
func (m *Mock) GetImport(ctx context.Context, key adsdao.ImportKey) (adsdao.Import, error) {
	args := m.Called(ctx, key)

	found, _ := args.Get(0).(adsdao.Import)

	return found, args.Error(1)
}

// SaveImportedAds returns the error set on the mock.
func (m *Mock) SaveImportedAds(ctx context.Context, key adsdao.ImportKey, adIDs []domain.AdID) error {
	return m.Called(ctx, key, adIDs).Error(0)
}

// LockPublications returns the error set on the mock.
func (m *Mock) LockPublications(ctx context.Context, userID domain.UserID) error {
	return m.Called(ctx, userID).Error(0)
}

// ListPublications returns the publications and the error set on the mock.
func (m *Mock) ListPublications(ctx context.Context, req adsdao.ListPublicationsRequest) ([]time.Time, error) {
	args := m.Called(ctx, req)

	publications, _ := args.Get(0).([]time.Time)

	return publications, args.Error(1)
}

// RecordPublication returns the error set on the mock.
func (m *Mock) RecordPublication(ctx context.Context, userID domain.UserID, adID domain.AdID) error {
	return m.Called(ctx, userID, adID).Error(0)
}

// Commit returns the error set on the mock.
func (m *Mock) Commit() error {
	return m.Called().Error(0)
}

// Rollback returns the error set on the mock.
func (m *Mock) Rollback() error {
	return m.Called().Error(0)
}
