package http

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"

	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

// adContent is what a user provides to publish an ad, whatever the version of the API it was sent to.
type adContent struct {
	Title      string
	PriceCents int64
	PhotoURL   string
}

// adBody is the JSON representation of an ad to publish, in a given version of the API.
type adBody interface {
	content() adContent
}

// createAdBody is the v1 representation, with a price in cents.
type createAdBody struct {
	Title      string `json:"title"`
	PriceCents int64  `json:"price_cents"`
	PhotoURL   string `json:"photo_url"`
}

func (b createAdBody) content() adContent {
	return adContent{Title: b.Title, PriceCents: b.PriceCents, PhotoURL: b.PhotoURL}
}

// createAdBodyV2 is the v2 representation, with a price in euros.
type createAdBodyV2 struct {
	Title    string `json:"title"`
	Price    price  `json:"price"`
	PhotoURL string `json:"photo_url"`
}

func (b createAdBodyV2) content() adContent {
	return adContent{Title: b.Title, PriceCents: int64(b.Price), PhotoURL: b.PhotoURL}
}

type createAdResponse struct {
	ID int64 `json:"id"`
}

// handlerCreateAd serves POST /ads.
func handlerCreateAd(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return createAdHandler[createAdBody](createAd)
}

// handlerCreateAdV2 serves POST /v2/ads.
func handlerCreateAdV2(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return createAdHandler[createAdBodyV2](createAd)
}

func createAdHandler[B adBody](createAd usecase.CreateAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var body B
		if err := decodeBody(r, &body); err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		ad := body.content()

		adID, err := createAd(r.Context(), usecase.CreateAdRequest{
			Title:      ad.Title,
			PriceCents: ad.PriceCents,
			PhotoURL:   ad.PhotoURL,
			OwnerID:    middleware.UserIDFromRequest(r),
		})
		if err != nil {
			writeCreateAdError(rw, err)
			return
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(createAdResponse{ID: int64(adID)})
	}
}

func writeCreateAdError(rw http.ResponseWriter, err error) {
	var quotaErr usecase.QuotaExceededError

	switch {
	case errors.As(err, &quotaErr):
		seconds := max(1, int(math.Ceil(quotaErr.RetryAfter.Seconds())))
		rw.Header().Set("Retry-After", strconv.Itoa(seconds))
		rw.WriteHeader(http.StatusTooManyRequests)
	case errors.Is(err, adsdao.ErrBusy):
		rw.Header().Set("Retry-After", "1")
		rw.WriteHeader(http.StatusServiceUnavailable)
	default:
		rw.WriteHeader(http.StatusInternalServerError)
	}
}
