package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// LockPublications makes the transactions publishing ads for the same user run one after the other. The lock is released when the transaction ends.
//
// A waiting transaction holds a connection of the pool, so it gives up with dao.ErrBusy after a short while: a single user cannot exhaust the pool for long.
func (d *DAO) LockPublications(ctx context.Context, userID domain.UserID) error {
	if _, err := d.runner().ExecContext(ctx, `SET LOCAL lock_timeout = '2s'`); err != nil {
		return fmt.Errorf("unable to set lock timeout: %w", err)
	}

	// The uuid cast normalizes the identifier: the same user always takes the same lock, whatever the case of the ID.
	const query = `SELECT pg_advisory_xact_lock(hashtextextended('ad_publications:' || ($1::uuid)::text, 0))`

	if _, err := d.runner().ExecContext(ctx, query, string(userID)); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" {
			return fmt.Errorf("unable to lock publications: %w", adsdao.ErrBusy)
		}

		return fmt.Errorf("unable to lock publications: %w", err)
	}

	return nil
}

// ListPublications returns when the user published their latest ads, most recent first.
func (d *DAO) ListPublications(ctx context.Context, req adsdao.ListPublicationsRequest) ([]time.Time, error) {
	const query = `
		SELECT p.created_at
		FROM ad_publications p
		WHERE p.user_id = $1::uuid
		  AND p.created_at > now() - make_interval(secs => $2)
		  AND ($3 OR EXISTS (SELECT 1 FROM ads WHERE ads.id = p.ad_id))
		ORDER BY p.created_at DESC
		LIMIT $4`

	rows, err := d.runner().QueryContext(ctx, query, string(req.UserID), req.Window.Seconds(), req.IncludeDeleted, req.Limit)
	if err != nil {
		return nil, fmt.Errorf("unable to list publications: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var publications []time.Time
	for rows.Next() {
		var createdAt time.Time
		if err := rows.Scan(&createdAt); err != nil {
			return nil, fmt.Errorf("unable to scan publication: %w", err)
		}

		publications = append(publications, createdAt)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unable to read publications: %w", err)
	}

	return publications, nil
}

// RecordPublication records that the user published an ad.
func (d *DAO) RecordPublication(ctx context.Context, userID domain.UserID, adID domain.AdID) error {
	const query = `INSERT INTO ad_publications (ad_id, user_id) VALUES ($1, $2::uuid)`

	if _, err := d.runner().ExecContext(ctx, query, int64(adID), string(userID)); err != nil {
		return fmt.Errorf("unable to record publication: %w", err)
	}

	return nil
}
