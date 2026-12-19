package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
)

func TestPublications(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("db down")

	t.Run("locks the publications of the user", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("SET LOCAL lock_timeout").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("pg_advisory_xact_lock").WithArgs("user-1").WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, dao.LockPublications(ctx, "user-1"))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns ErrBusy when the lock takes too long", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("SET LOCAL lock_timeout").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("pg_advisory_xact_lock").WillReturnError(&pgconn.PgError{Code: "55P03"})

		assert.ErrorIs(t, dao.LockPublications(ctx, "user-1"), adsdao.ErrBusy)
	})

	t.Run("lists the latest publications", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		now := time.Now()
		mock.ExpectQuery("FROM ad_publications").WithArgs("user-1", float64(86400), true, 5).
			WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now).AddRow(now.Add(-time.Hour)))

		got, err := dao.ListPublications(ctx, adsdao.ListPublicationsRequest{UserID: "user-1", Window: 24 * time.Hour, IncludeDeleted: true, Limit: 5})

		require.NoError(t, err)
		assert.Equal(t, []time.Time{now, now.Add(-time.Hour)}, got)
	})

	t.Run("records a publication", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("INSERT INTO ad_publications").WithArgs(int64(7), "user-1").WillReturnResult(sqlmock.NewResult(0, 1))

		require.NoError(t, dao.RecordPublication(ctx, "user-1", 7))
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("returns database errors", func(t *testing.T) {
		dao, mock := newMockDAO(t)
		mock.ExpectExec("SET LOCAL lock_timeout").WillReturnError(boom)
		mock.ExpectExec("SET LOCAL lock_timeout").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("pg_advisory_xact_lock").WillReturnError(boom)
		mock.ExpectQuery("FROM ad_publications").WillReturnError(boom)
		mock.ExpectExec("INSERT INTO ad_publications").WillReturnError(boom)

		assert.ErrorIs(t, dao.LockPublications(ctx, "user-1"), boom)
		assert.ErrorIs(t, dao.LockPublications(ctx, "user-1"), boom)
		_, err := dao.ListPublications(ctx, adsdao.ListPublicationsRequest{})
		assert.ErrorIs(t, err, boom)
		assert.ErrorIs(t, dao.RecordPublication(ctx, "user-1", 7), boom)
	})
}
