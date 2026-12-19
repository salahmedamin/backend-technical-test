package usecase_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/mock"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestCreateAd(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("connection reset")
	strict := usecase.QuotaOptions{CountDeletedAds: true}
	flexible := usecase.QuotaOptions{CountDeletedAds: false}

	ucReq := usecase.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}
	daoReq := adsdao.CreateAdRequest{
		Title:      "mountain bike",
		PriceCents: 15000,
		PhotoURL:   "https://example.com/bike.jpg",
		OwnerID:    "user-1",
	}

	// publications returns n publications, one per hour, the latest one being an hour old.
	publications := func(n int) []time.Time {
		var times []time.Time
		for i := range n {
			times = append(times, time.Now().Add(-time.Duration(i+1)*time.Hour))
		}

		return times
	}

	// newTx returns a mock with an opened transaction, where the user already published some ads.
	newTx := func(t *testing.T, includeDeleted bool, published []time.Time) *mock.Mock {
		m := mock.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("LockPublications", ctx, domain.UserID("user-1")).Return(nil)
		m.On("ListPublications", ctx, adsdao.ListPublicationsRequest{
			UserID: "user-1", Window: 24 * time.Hour, IncludeDeleted: includeDeleted, Limit: 5,
		}).Return(published, nil)

		return m
	}

	t.Run("creates and records an ad below the quota", func(t *testing.T) {
		for _, published := range []int{0, 4} {
			m := newTx(t, true, publications(published))
			m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
			m.On("RecordPublication", ctx, domain.UserID("user-1"), domain.AdID(7)).Return(nil)
			m.On("Commit").Return(nil)

			got, err := usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)

			require.NoError(t, err)
			assert.Equal(t, domain.AdID(7), got)
		}
	})

	t.Run("refuses an ad above the quota", func(t *testing.T) {
		m := newTx(t, true, publications(5))

		_, err := usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)

		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		// The oldest of the 5 ads was published 5 hours ago.
		assert.InDelta(t, 19*time.Hour, quotaErr.RetryAfter, float64(time.Minute))
		m.AssertNotCalled(t, "CreateAd", testifymock.Anything, testifymock.Anything)
		m.AssertNotCalled(t, "Commit")
	})

	t.Run("ignores deleted ads when configured to", func(t *testing.T) {
		m := newTx(t, false, publications(5))

		_, err := usecase.NewCreateAdFunc(m, flexible)(ctx, ucReq)

		assert.ErrorAs(t, err, &usecase.QuotaExceededError{})
	})

	t.Run("locks before counting", func(t *testing.T) {
		m := mock.New(t)
		m.On("Begin", ctx).Return(nil)
		m.On("Rollback").Return(nil)
		m.On("LockPublications", ctx, domain.UserID("user-1")).Return(adsdao.ErrBusy)

		_, err := usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)

		assert.ErrorIs(t, err, adsdao.ErrBusy)
		m.AssertNotCalled(t, "ListPublications", testifymock.Anything, testifymock.Anything)
	})

	t.Run("does not commit when a step fails", func(t *testing.T) {
		m := newTx(t, true, nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(0), boom)
		_, err := usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)
		assert.ErrorIs(t, err, boom)

		m = newTx(t, true, nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("RecordPublication", ctx, domain.UserID("user-1"), domain.AdID(7)).Return(boom)
		_, err = usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)
		assert.ErrorIs(t, err, boom)
	})

	t.Run("returns transaction errors", func(t *testing.T) {
		m := mock.New(t)
		m.On("Begin", ctx).Return(boom)
		_, err := usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)
		assert.ErrorIs(t, err, boom)

		m = newTx(t, true, nil)
		m.On("CreateAd", ctx, daoReq).Return(domain.AdID(7), nil)
		m.On("RecordPublication", ctx, domain.UserID("user-1"), domain.AdID(7)).Return(nil)
		m.On("Commit").Return(boom)
		_, err = usecase.NewCreateAdFunc(m, strict)(ctx, ucReq)
		assert.ErrorIs(t, err, boom)
	})
}
