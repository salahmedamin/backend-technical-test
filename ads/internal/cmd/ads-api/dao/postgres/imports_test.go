package postgres

import (
	"context"
	"errors"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

func TestImports(t *testing.T) {
	ctx := context.Background()
	key := adsdao.ImportKey{UserID: "user-1", IdempotencyKey: "key-1"}
	boom := errors.New("db down")

	t.Run("claims a free key", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO ad_imports").WithArgs("user-1", "key-1", "hash").WillReturnResult(sqlmock.NewResult(0, 1))

		claimed, err := dao.ClaimImport(ctx, key, "hash")

		require.NoError(t, err)
		assert.True(t, claimed)
	})

	t.Run("does not claim a used key", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO ad_imports").WillReturnResult(sqlmock.NewResult(0, 0))

		claimed, err := dao.ClaimImport(ctx, key, "hash")

		require.NoError(t, err)
		assert.False(t, claimed)
	})

	t.Run("returns a previous import", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectQuery("SELECT fingerprint, ad_ids").WithArgs("user-1", "key-1").
			WillReturnRows(sqlmock.NewRows([]string{"fingerprint", "ad_ids"}).AddRow("hash", []byte("[10, 11]")))

		got, err := dao.GetImport(ctx, key)

		require.NoError(t, err)
		assert.Equal(t, adsdao.Import{Fingerprint: "hash", AdIDs: []domain.AdID{10, 11}}, got)
	})

	t.Run("saves the imported ads", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("UPDATE ad_imports").WithArgs("user-1", "key-1", "[10,11]").WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, dao.SaveImportedAds(ctx, key, []domain.AdID{10, 11}))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns database errors", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO ad_imports").WillReturnError(boom)
		mock.ExpectQuery("SELECT fingerprint, ad_ids").WillReturnError(boom)
		mock.ExpectExec("UPDATE ad_imports").WillReturnError(boom)

		_, err := dao.ClaimImport(ctx, key, "hash")
		assert.ErrorIs(t, err, boom)
		_, err = dao.GetImport(ctx, key)
		assert.ErrorIs(t, err, boom)
		assert.ErrorIs(t, dao.SaveImportedAds(ctx, key, nil), boom)
	})
}
