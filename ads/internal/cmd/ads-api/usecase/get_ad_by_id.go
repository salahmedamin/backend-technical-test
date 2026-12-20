package usecase

import (
	"context"
	"fmt"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	usersclient "github.mpi-internal.com/leboncoin/backend-hiring-assessment/users/pkg"
)

type (
	// GetAdByIDFunc returns a single ad with the nickname of its owner. It fails with ErrorCodeNotFound when no ad
	// matches the identifier.
	GetAdByIDFunc func(ctx context.Context, id domain.AdID) (AdDetails, error)

	// AdDetails is an ad with the nickname of the user who published it.
	AdDetails struct {
		domain.Ad
		// Username is the nickname of the owner. It is empty when the user service could not give it.
		Username string
	}

	getAdByID struct {
		adDAO adsdao.DAO
		users usersclient.UserClient
	}
)

// NewGetAdByIDFunc returns a GetAdByIDFunc reading ads from the given DAO and nicknames from the given user client.
func NewGetAdByIDFunc(adDAO adsdao.DAO, users usersclient.UserClient) GetAdByIDFunc {
	return getAdByID{adDAO: adDAO, users: users}.getAdByID
}

func (uc getAdByID) getAdByID(ctx context.Context, id domain.AdID) (AdDetails, error) {
	found, err := uc.adDAO.GetAdByID(ctx, id)
	if err != nil {
		return AdDetails{}, fmt.Errorf("unable to get ad %s: %w", id, err)
	}

	return AdDetails{Ad: found, Username: uc.username(ctx, found.UserID)}, nil
}

// username returns the nickname of the user, or an empty string when the user service cannot give it: the ad is
// still worth showing without it. The user client logs the failure.
func (uc getAdByID) username(ctx context.Context, userID domain.UserID) string {
	user, err := uc.users.GetUserByID(ctx, userID)
	if err != nil {
		return ""
	}

	return user.Nickname
}

// TODO: remove this code
// func (uc getAdByID) getAdByIDLegacy(ctx context.Context, id model.AdID) (model.Ad, error) {
// 	ads, err := uc.adDAO.SearchAds(ctx, adsdao.SearchAdsRequest{})
// 	if err != nil {
// 		return model.Ad{}, fmt.Errorf("unable to list ads: %w", err)
// 	}
//
// 	for _, ad := range ads {
// 		if ad.ID == id {
// 			return ad, nil
// 		}
// 	}
//
// 	return model.Ad{}, adsdao.ErrNotFound
// }
