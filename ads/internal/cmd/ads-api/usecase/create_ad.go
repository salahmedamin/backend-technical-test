package usecase

import (
	"context"
	"fmt"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

const (
	// maxPublications is how many ads a user can create manually per publicationWindow. Bulk imports are not concerned.
	maxPublications   = 5
	publicationWindow = 24 * time.Hour
)

type (
	// CreateAdFunc creates an ad owned by the calling user. It fails with a QuotaExceededError when the user published too many ads recently.
	CreateAdFunc func(ctx context.Context, req CreateAdRequest) (domain.AdID, error)

	// CreateAdRequest describes the ad to create. OwnerID is the authenticated user: a caller can never create an ad on behalf of someone else.
	CreateAdRequest struct {
		Title      string
		PriceCents int64
		PhotoURL   string
		OwnerID    domain.UserID
	}

	// QuotaOptions configures the publication quota.
	QuotaOptions struct {
		// CountDeletedAds tells whether an ad still counts once deleted. When false, deleting a recent ad allows its owner to publish another one.
		CountDeletedAds bool
	}

	// QuotaExceededError is returned when a user already published as many ads as allowed.
	QuotaExceededError struct {
		// RetryAfter is how long the user has to wait before publishing again.
		RetryAfter time.Duration
	}

	createAd struct {
		adDAO adsdao.DAO
		quota QuotaOptions
	}
)

// Error implements the error interface.
func (e QuotaExceededError) Error() string {
	return fmt.Sprintf("publication quota exceeded, retry in %s", e.RetryAfter)
}

// NewCreateAdFunc returns a CreateAdFunc backed by the given DAO.
func NewCreateAdFunc(adDAO adsdao.DAO, quota QuotaOptions) CreateAdFunc {
	return createAd{adDAO: adDAO, quota: quota}.createAd
}

func (uc createAd) createAd(ctx context.Context, req CreateAdRequest) (domain.AdID, error) {
	tx, err := uc.adDAO.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("unable to start ad creation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := uc.checkQuota(ctx, tx, req.OwnerID); err != nil {
		return 0, err
	}

	adID, err := tx.CreateAd(ctx, adsdao.CreateAdRequest{
		Title:      req.Title,
		PriceCents: req.PriceCents,
		PhotoURL:   req.PhotoURL,
		OwnerID:    req.OwnerID,
	})
	if err != nil {
		return 0, fmt.Errorf("unable to create ad: %w", err)
	}

	if err := tx.RecordPublication(ctx, req.OwnerID, adID); err != nil {
		return 0, fmt.Errorf("unable to record publication: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("unable to commit ad creation: %w", err)
	}

	return adID, nil
}

// checkQuota fails when the user cannot publish another ad. It holds a lock until the end of the transaction: without it, parallel requests would all see the same count and exceed the quota together.
func (uc createAd) checkQuota(ctx context.Context, tx adsdao.Tx, userID domain.UserID) error {
	if err := tx.LockPublications(ctx, userID); err != nil {
		return fmt.Errorf("unable to lock publications: %w", err)
	}

	publications, err := tx.ListPublications(ctx, adsdao.ListPublicationsRequest{
		UserID:         userID,
		Window:         publicationWindow,
		IncludeDeleted: uc.quota.CountDeletedAds,
		Limit:          maxPublications,
	})
	if err != nil {
		return fmt.Errorf("unable to list publications: %w", err)
	}

	if len(publications) < maxPublications {
		return nil
	}

	// A slot is freed when the oldest of the latest publications leaves the window.
	oldest := publications[len(publications)-1]

	return QuotaExceededError{RetryAfter: time.Until(oldest.Add(publicationWindow))}
}
