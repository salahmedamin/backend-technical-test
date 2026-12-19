package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ErrIdempotencyKeyReused is returned when an idempotency key was already used to import different ads.
var ErrIdempotencyKeyReused = errors.New("idempotency key already used for another import")

type (
	// ImportAdsFunc creates several ads at once: either all of them are created, or none.
	ImportAdsFunc func(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error)

	// ImportAdsRequest describes the ads to import.
	ImportAdsRequest struct {
		// OwnerID is the authenticated user.
		OwnerID domain.UserID
		// IdempotencyKey identifies the import. Sending it again returns the ads created the first time. Retries are not detected when it is empty.
		IdempotencyKey string
		Ads            []ImportedAd
	}

	// ImportedAd is a single ad of an import.
	ImportedAd struct {
		Title      string
		PriceCents int64
		PhotoURL   string
	}

	importAds struct {
		adDAO adsdao.DAO
	}
)

// NewImportAdsFunc returns an ImportAdsFunc backed by the given DAO.
func NewImportAdsFunc(adDAO adsdao.DAO) ImportAdsFunc {
	return importAds{adDAO: adDAO}.importAds
}

func (uc importAds) importAds(ctx context.Context, req ImportAdsRequest) ([]domain.AdID, error) {
	if len(req.Ads) == 0 {
		return nil, nil
	}

	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("unable to start import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	key := adsdao.ImportKey{UserID: req.OwnerID, IdempotencyKey: req.IdempotencyKey}

	if req.IdempotencyKey != "" {
		fingerprint, err := fingerprintAds(req.Ads)
		if err != nil {
			return nil, err
		}

		claimed, err := tx.ClaimImport(ctx, key, fingerprint)
		if err != nil {
			return nil, fmt.Errorf("unable to claim import: %w", err)
		}

		if !claimed {
			return previousImport(ctx, tx, key, fingerprint)
		}
	}

	adIDs := make([]domain.AdID, 0, len(req.Ads))

	for i, ad := range req.Ads {
		adID, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
			Title:      ad.Title,
			PriceCents: ad.PriceCents,
			PhotoURL:   ad.PhotoURL,
			OwnerID:    req.OwnerID,
		})
		if err != nil {
			return nil, fmt.Errorf("unable to import ad #%d: %w", i, err)
		}

		adIDs = append(adIDs, adID)
	}

	if req.IdempotencyKey != "" {
		if err := tx.SaveImportedAds(ctx, key, adIDs); err != nil {
			return nil, fmt.Errorf("unable to save import: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("unable to commit import: %w", err)
	}

	return adIDs, nil
}

// previousImport returns the ads created by the import that already used the key.
func previousImport(ctx context.Context, store adsdao.Tx, key adsdao.ImportKey, fingerprint string) ([]domain.AdID, error) {
	previous, err := store.GetImport(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("unable to get previous import: %w", err)
	}

	if previous.Fingerprint != fingerprint {
		return nil, ErrIdempotencyKeyReused
	}

	return previous.AdIDs, nil
}

// fingerprintAds identifies the content of an import.
func fingerprintAds(ads []ImportedAd) (string, error) {
	content, err := json.Marshal(ads)
	if err != nil {
		return "", fmt.Errorf("unable to fingerprint import: %w", err)
	}

	sum := sha256.Sum256(content)

	return hex.EncodeToString(sum[:]), nil
}
