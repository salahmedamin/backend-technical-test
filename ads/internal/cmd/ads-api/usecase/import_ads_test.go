package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestImportAds(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("db down")
	ads := []usecase.ImportedAd{
		{Title: "bike", PriceCents: 5000, PhotoURL: "p1"},
		{Title: "car", PriceCents: 200000, PhotoURL: "p2"},
	}
	bike := adsdao.CreateAdRequest{Title: "bike", PriceCents: 5000, PhotoURL: "p1", OwnerID: "user-1"}
	car := adsdao.CreateAdRequest{Title: "car", PriceCents: 200000, PhotoURL: "p2", OwnerID: "user-1"}
	key := adsdao.ImportKey{UserID: "user-1", IdempotencyKey: "key-1"}

	// newTx returns a mock with an opened transaction, which is always rolled back: this does nothing once committed.
	newTx := func(t *testing.T) *mock.Mock {
		m := mock.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)

		return m
	}

	t.Run("creates every ad in one transaction", func(t *testing.T) {
		m := newTx(t)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil).Once()
		m.On("CreateAd", ctx, car).Return(domain.AdID(11), nil).Once()
		m.On("Commit").Return(nil).Once()

		got, err := usecase.NewImportAdsFunc(m)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", Ads: ads})

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("creates nothing when an ad fails", func(t *testing.T) {
		m := newTx(t)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(0), boom)

		got, err := usecase.NewImportAdsFunc(m)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", Ads: ads})

		assert.ErrorIs(t, err, boom)
		assert.Nil(t, got)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("stores the result under the idempotency key", func(t *testing.T) {
		m := newTx(t)
		m.On("ClaimImport", ctx, key, testifymock.Anything).Return(true, nil)
		m.On("CreateAd", ctx, bike).Return(domain.AdID(10), nil)
		m.On("CreateAd", ctx, car).Return(domain.AdID(11), nil)
		m.On("SaveImportedAds", ctx, key, []domain.AdID{10, 11}).Return(nil)
		m.On("Commit").Return(nil)

		got, err := usecase.NewImportAdsFunc(m)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "key-1", Ads: ads})

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	// retry imports ads with a key that was already used to import the reference ads.
	retry := func(t *testing.T, ads, reference []usecase.ImportedAd) ([]domain.AdID, error) {
		var fingerprint string

		first := newTx(t)
		first.On("ClaimImport", ctx, key, testifymock.Anything).
			Run(func(args testifymock.Arguments) { fingerprint = args.String(2) }).Return(false, boom)
		_, err := usecase.NewImportAdsFunc(first)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "key-1", Ads: reference})
		require.ErrorIs(t, err, boom)

		m := newTx(t)
		m.On("ClaimImport", ctx, key, testifymock.Anything).Return(false, nil)
		m.On("GetImport", ctx, key).Return(adsdao.Import{Fingerprint: fingerprint, AdIDs: []domain.AdID{10, 11}}, nil)
		defer m.AssertNotCalled(t, "CreateAd", testifymock.Anything, testifymock.Anything)

		return usecase.NewImportAdsFunc(m)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", IdempotencyKey: "key-1", Ads: ads})
	}

	t.Run("returns the same ads when retried", func(t *testing.T) {
		got, err := retry(t, ads, ads)

		require.NoError(t, err)
		assert.Equal(t, []domain.AdID{10, 11}, got)
	})

	t.Run("refuses a key used for other ads", func(t *testing.T) {
		_, err := retry(t, ads, ads[:1])

		assert.ErrorIs(t, err, usecase.ErrIdempotencyKeyReused)
	})

	t.Run("does nothing without ads", func(t *testing.T) {
		got, err := usecase.NewImportAdsFunc(mock.New(t))(ctx, usecase.ImportAdsRequest{OwnerID: "user-1"})

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("returns transaction errors", func(t *testing.T) {
		m := mock.New(t)
		m.On("Begin", ctx).Return(boom)

		_, err := usecase.NewImportAdsFunc(m)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", Ads: ads})
		assert.ErrorIs(t, err, boom)

		m = newTx(t)
		m.On("CreateAd", ctx, testifymock.Anything).Return(domain.AdID(1), nil)
		m.On("Commit").Return(boom)

		_, err = usecase.NewImportAdsFunc(m)(ctx, usecase.ImportAdsRequest{OwnerID: "user-1", Ads: ads})
		assert.ErrorIs(t, err, boom)
	})
}
