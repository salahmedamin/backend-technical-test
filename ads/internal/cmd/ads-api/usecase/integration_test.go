package usecase_test

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao/postgres"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

// The tests of this file check what mocks cannot: how PostgreSQL behaves with parallel requests. They are skipped unless TEST_DATABASE_URL is set.

func newIntegrationDAO(t *testing.T) *postgres.DAO {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	dao, err := postgres.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = dao.Close() })

	return dao
}

// newUserID returns a random user, so that tests never see the ads of one another.
func newUserID() domain.UserID {
	var b [16]byte
	_, _ = rand.Read(b[:])

	return domain.UserID(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]))
}

func countAds(t *testing.T, dao *postgres.DAO, userID domain.UserID) int {
	t.Helper()

	ads, err := dao.SearchAds(context.Background(), adsdao.SearchAdsRequest{OwnerID: userID})
	require.NoError(t, err)

	return len(ads)
}

// inParallel starts n calls at the same time and waits for all of them.
func inParallel(n int, call func(i int)) {
	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := range n {
		wg.Go(func() {
			<-start
			call(i)
		})
	}

	close(start)
	wg.Wait()
}

func TestIntegration_ImportAds(t *testing.T) {
	dao := newIntegrationDAO(t)
	importAds := usecase.NewImportAdsFunc(dao)
	ctx := context.Background()
	ads := []usecase.ImportedAd{{Title: "bike", PriceCents: 1}, {Title: "car", PriceCents: 2}, {Title: "sofa", PriceCents: 3}}
	// PostgreSQL rejects texts containing a zero byte.
	failing := []usecase.ImportedAd{{Title: "bike", PriceCents: 1}, {Title: "\x00"}}

	t.Run("a failed import creates nothing and can be retried with the same key", func(t *testing.T) {
		userID := newUserID()

		_, err := importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, IdempotencyKey: "key", Ads: failing})
		require.Error(t, err)
		assert.Zero(t, countAds(t, dao, userID))

		ids, err := importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, IdempotencyKey: "key", Ads: ads})
		require.NoError(t, err)
		assert.Len(t, ids, 3)
		assert.Equal(t, 3, countAds(t, dao, userID))
	})

	t.Run("parallel imports with the same key create the ads once", func(t *testing.T) {
		userID := newUserID()
		results := make([][]domain.AdID, 20)
		errs := make([]error, 20)

		inParallel(20, func(i int) {
			results[i], errs[i] = importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, IdempotencyKey: "key", Ads: ads})
		})

		for i := range results {
			require.NoError(t, errs[i])
			assert.Equal(t, results[0], results[i])
		}
		assert.Len(t, results[0], 3)
		assert.Equal(t, 3, countAds(t, dao, userID))
	})

	t.Run("a key cannot be reused for other ads", func(t *testing.T) {
		userID := newUserID()

		_, err := importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, IdempotencyKey: "key", Ads: ads})
		require.NoError(t, err)

		_, err = importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, IdempotencyKey: "key", Ads: ads[:1]})
		assert.ErrorIs(t, err, usecase.ErrIdempotencyKeyReused)
	})

	t.Run("users can pick the same key", func(t *testing.T) {
		for range 2 {
			userID := newUserID()
			_, err := importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, IdempotencyKey: "key", Ads: ads})
			require.NoError(t, err)
			assert.Equal(t, 3, countAds(t, dao, userID))
		}
	})
}

func TestIntegration_CreateAdQuota(t *testing.T) {
	dao := newIntegrationDAO(t)
	ctx := context.Background()
	strict := usecase.NewCreateAdFunc(dao, usecase.QuotaOptions{CountDeletedAds: true})
	flexible := usecase.NewCreateAdFunc(dao, usecase.QuotaOptions{CountDeletedAds: false})
	deleteAd := usecase.NewDeleteAdFunc(dao)

	// publish creates n ads and returns the last one.
	publish := func(t *testing.T, createAd usecase.CreateAdFunc, userID domain.UserID, n int) domain.AdID {
		t.Helper()

		var last domain.AdID
		for range n {
			adID, err := createAd(ctx, usecase.CreateAdRequest{Title: "bike", OwnerID: userID})
			require.NoError(t, err)
			last = adID
		}

		return last
	}
	assertRefused := func(t *testing.T, createAd usecase.CreateAdFunc, userID domain.UserID) {
		t.Helper()

		_, err := createAd(ctx, usecase.CreateAdRequest{Title: "bike", OwnerID: userID})

		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		assert.InDelta(t, 24*time.Hour, quotaErr.RetryAfter, float64(time.Minute))
	}

	t.Run("parallel requests cannot exceed the quota", func(t *testing.T) {
		userID := newUserID()
		errs := make([]error, 30)

		inParallel(30, func(i int) {
			id := userID
			if i%2 == 0 {
				// The same user, written differently.
				id = domain.UserID(strings.ToUpper(string(userID)))
			}
			_, errs[i] = strict(ctx, usecase.CreateAdRequest{Title: "bike", OwnerID: id})
		})

		created := 0
		for _, err := range errs {
			if err == nil {
				created++
			} else {
				assert.ErrorAs(t, err, &usecase.QuotaExceededError{})
			}
		}
		assert.Equal(t, 5, created)
		assert.Equal(t, 5, countAds(t, dao, userID))
	})

	t.Run("a deleted ad counts in strict mode only", func(t *testing.T) {
		userID := newUserID()
		adID := publish(t, strict, userID, 5)
		require.NoError(t, deleteAd(ctx, usecase.DeleteAdRequest{AdID: adID, UserID: userID}))

		assertRefused(t, strict, userID)
		publish(t, flexible, userID, 1)
		assertRefused(t, flexible, userID)
	})

	t.Run("imports are independent from the quota", func(t *testing.T) {
		userID := newUserID()
		importAds := usecase.NewImportAdsFunc(dao)
		ads := make([]usecase.ImportedAd, 10)

		_, err := importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, Ads: ads})
		require.NoError(t, err)
		publish(t, strict, userID, 5)
		assertRefused(t, strict, userID)
		_, err = importAds(ctx, usecase.ImportAdsRequest{OwnerID: userID, Ads: ads})
		require.NoError(t, err)

		assert.Equal(t, 25, countAds(t, dao, userID))
	})

	t.Run("a failed creation does not use the quota", func(t *testing.T) {
		userID := newUserID()
		for range 5 {
			_, err := strict(ctx, usecase.CreateAdRequest{Title: "\x00", OwnerID: userID})
			require.Error(t, err)
		}

		publish(t, strict, userID, 5)
	})

	t.Run("a slot is freed 24 hours after an ad", func(t *testing.T) {
		userID := newUserID()
		adID := publish(t, strict, userID, 5)

		db, err := sql.Open("pgx", os.Getenv("TEST_DATABASE_URL"))
		require.NoError(t, err)
		defer func() { _ = db.Close() }()

		moveTo := func(age string) {
			_, err := db.ExecContext(ctx, `UPDATE ad_publications SET created_at = now() - $2::interval WHERE ad_id = $1`, int64(adID), age)
			require.NoError(t, err)
		}

		moveTo("23 hours 59 minutes")
		_, err = strict(ctx, usecase.CreateAdRequest{Title: "bike", OwnerID: userID})
		var quotaErr usecase.QuotaExceededError
		require.ErrorAs(t, err, &quotaErr)
		assert.InDelta(t, time.Minute, quotaErr.RetryAfter, float64(10*time.Second))

		moveTo("24 hours 1 second")
		publish(t, strict, userID, 1)
		_, err = strict(ctx, usecase.CreateAdRequest{Title: "bike", OwnerID: userID})
		require.ErrorAs(t, err, &quotaErr)
	})
}
