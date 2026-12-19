package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestDeleteAd(t *testing.T) {
	ctx := context.Background()
	ad := domain.Ad{ID: 42, Title: "bike", UserID: "user-a"}

	t.Run("deletes an ad of the caller", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetAdByID", ctx, domain.AdID(42)).Return(ad, nil)
		m.On("DeleteAd", ctx, domain.AdID(42)).Return(nil)

		require.NoError(t, usecase.NewDeleteAdFunc(m)(ctx, usecase.DeleteAdRequest{AdID: 42, UserID: "user-a"}))
	})

	t.Run("compares user IDs case-insensitively", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetAdByID", ctx, domain.AdID(42)).Return(ad, nil)
		m.On("DeleteAd", ctx, domain.AdID(42)).Return(nil)

		require.NoError(t, usecase.NewDeleteAdFunc(m)(ctx, usecase.DeleteAdRequest{AdID: 42, UserID: "USER-A"}))
	})

	t.Run("refuses to delete the ad of someone else", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetAdByID", ctx, domain.AdID(42)).Return(ad, nil)

		err := usecase.NewDeleteAdFunc(m)(ctx, usecase.DeleteAdRequest{AdID: 42, UserID: "user-b"})

		assert.ErrorIs(t, err, usecase.ErrNotOwner)
		m.AssertNotCalled(t, "DeleteAd", ctx, domain.AdID(42))
	})

	t.Run("error no ad found", func(t *testing.T) {
		m := mock.New(t)
		m.On("GetAdByID", ctx, domain.AdID(42)).Return(domain.Ad{}, adsdao.ErrNotFound)

		err := usecase.NewDeleteAdFunc(m)(ctx, usecase.DeleteAdRequest{AdID: 42, UserID: "user-a"})

		assert.ErrorIs(t, err, adsdao.ErrNotFound)
	})

	t.Run("error from dao", func(t *testing.T) {
		m := mock.New(t)
		dbErr := errors.New("connection reset")
		m.On("GetAdByID", ctx, domain.AdID(42)).Return(ad, nil)
		m.On("DeleteAd", ctx, domain.AdID(42)).Return(dbErr)

		err := usecase.NewDeleteAdFunc(m)(ctx, usecase.DeleteAdRequest{AdID: 42, UserID: "user-a"})

		assert.ErrorIs(t, err, dbErr)
	})
}
