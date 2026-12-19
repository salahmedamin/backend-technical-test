package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
)

// ErrNotOwner is returned when a user tries to act on an ad published by someone else.
var ErrNotOwner = errors.New("ad belongs to another user")

type (
	// DeleteAdFunc deletes an ad. It fails with dao.ErrNotFound when the ad does not exist, and with ErrNotOwner when the caller did not publish it.
	DeleteAdFunc func(ctx context.Context, req DeleteAdRequest) error

	// DeleteAdRequest describes the ad to delete. UserID is the authenticated user.
	DeleteAdRequest struct {
		AdID   domain.AdID
		UserID domain.UserID
	}

	deleteAd struct {
		adDAO adsdao.DAO
	}
)

// NewDeleteAdFunc returns a DeleteAdFunc backed by the given DAO.
func NewDeleteAdFunc(adDAO adsdao.DAO) DeleteAdFunc {
	return deleteAd{adDAO: adDAO}.deleteAd
}

func (uc deleteAd) deleteAd(ctx context.Context, req DeleteAdRequest) error {
	// The owner of an ad never changes, so checking it before deleting is not racy.
	ad, err := uc.adDAO.GetAdByID(ctx, req.AdID)
	if err != nil {
		return fmt.Errorf("unable to get ad %s: %w", req.AdID, err)
	}

	// User IDs are UUIDs, which are case-insensitive: the database always returns them in lower case, the caller may not.
	if !strings.EqualFold(ad.UserID.String(), req.UserID.String()) {
		return fmt.Errorf("unable to delete ad %s: %w", req.AdID, ErrNotOwner)
	}

	if err := uc.adDAO.DeleteAd(ctx, req.AdID); err != nil {
		return fmt.Errorf("unable to delete ad %s: %w", req.AdID, err)
	}

	return nil
}
