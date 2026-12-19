package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ClaimImport reserves an idempotency key, and returns false when an import already used it.
//
// When another transaction is claiming the same key, PostgreSQL makes this call wait for its outcome: the key is free again if that transaction rolls back.
func (d *DAO) ClaimImport(ctx context.Context, key adsdao.ImportKey, fingerprint string) (bool, error) {
	const query = `
		INSERT INTO ad_imports (user_id, idempotency_key, fingerprint)
		VALUES ($1::uuid, $2, $3)
		ON CONFLICT DO NOTHING`

	result, err := d.runner().ExecContext(ctx, query, string(key.UserID), key.IdempotencyKey, fingerprint)
	if err != nil {
		return false, fmt.Errorf("unable to claim import: %w", err)
	}

	claimed, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("unable to count claimed imports: %w", err)
	}

	return claimed == 1, nil
}

// GetImport returns the import made with the given key.
func (d *DAO) GetImport(ctx context.Context, key adsdao.ImportKey) (adsdao.Import, error) {
	const query = `SELECT fingerprint, ad_ids FROM ad_imports WHERE user_id = $1::uuid AND idempotency_key = $2`

	var (
		found adsdao.Import
		ids   []byte
	)

	if err := d.runner().QueryRowContext(ctx, query, string(key.UserID), key.IdempotencyKey).Scan(&found.Fingerprint, &ids); err != nil {
		return adsdao.Import{}, fmt.Errorf("unable to get import: %w", err)
	}

	if err := json.Unmarshal(ids, &found.AdIDs); err != nil {
		return adsdao.Import{}, fmt.Errorf("unable to decode imported ad ids: %w", err)
	}

	return found, nil
}

// SaveImportedAds stores the ads created by the import made with the given key.
func (d *DAO) SaveImportedAds(ctx context.Context, key adsdao.ImportKey, adIDs []domain.AdID) error {
	const query = `UPDATE ad_imports SET ad_ids = $3::jsonb WHERE user_id = $1::uuid AND idempotency_key = $2`

	ids, err := json.Marshal(adIDs)
	if err != nil {
		return fmt.Errorf("unable to encode imported ad ids: %w", err)
	}

	if _, err := d.runner().ExecContext(ctx, query, string(key.UserID), key.IdempotencyKey, string(ids)); err != nil {
		return fmt.Errorf("unable to save imported ads: %w", err)
	}

	return nil
}
