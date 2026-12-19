package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

// getAdResponse is the v1 representation of an ad, with a price in cents.
type getAdResponse struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	PriceCents int64     `json:"price_cents"`
	PhotoURL   string    `json:"photo_url"`
	UserID     string    `json:"user_id"`
	Username   *string   `json:"username"`
	CreatedAt  time.Time `json:"created_at"`
}

func adToGetAdResponse(a usecase.AdDetails) getAdResponse {
	return getAdResponse{
		ID:         int64(a.ID),
		Title:      a.Title,
		PriceCents: a.Price,
		PhotoURL:   a.PhotoURL,
		UserID:     a.UserID.String(),
		Username:   username(a),
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

// getAdResponseV2 is the v2 representation of an ad, with a price in euros.
type getAdResponseV2 struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Price     price     `json:"price"`
	PhotoURL  string    `json:"photo_url"`
	UserID    string    `json:"user_id"`
	Username  *string   `json:"username"`
	CreatedAt time.Time `json:"created_at"`
}

func adToGetAdResponseV2(a usecase.AdDetails) getAdResponseV2 {
	return getAdResponseV2{
		ID:        int64(a.ID),
		Title:     a.Title,
		Price:     price(a.Price),
		PhotoURL:  a.PhotoURL,
		UserID:    a.UserID.String(),
		Username:  username(a),
		CreatedAt: a.CreatedAt.UTC(),
	}
}

// username returns the nickname of the owner, or nil, written as null, when it is unknown.
func username(a usecase.AdDetails) *string {
	if a.Username == "" {
		return nil
	}

	return &a.Username
}

// handlerGetAd serves GET /ads/{adID}.
func handlerGetAd(getAd usecase.GetAdByIDFunc) http.HandlerFunc {
	return getAdHandler(getAd, adToGetAdResponse)
}

// handlerGetAdV2 serves GET /v2/ads/{adID}.
func handlerGetAdV2(getAd usecase.GetAdByIDFunc) http.HandlerFunc {
	return getAdHandler(getAd, adToGetAdResponseV2)
}

func getAdHandler[R any](getAd usecase.GetAdByIDFunc, toResponse func(usecase.AdDetails) R) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		adID, err := adIDFromURL(r)
		if err != nil {
			rw.WriteHeader(http.StatusBadRequest)

			return
		}

		ad, err := getAd(r.Context(), adID)
		if err != nil {
			if errors.Is(err, adsdao.ErrNotFound) {
				rw.WriteHeader(http.StatusNotFound)
			} else {
				rw.WriteHeader(http.StatusInternalServerError)
			}

			return
		}

		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(toResponse(ad))
	}
}
