package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

const (
	// headerIdempotencyKey lets a client retry an import without creating its ads twice.
	headerIdempotencyKey = "Idempotency-Key"

	maxIdempotencyKeyLength = 255
)

type importBody[B adBody] struct {
	Ads []B `json:"ads"`
}

type importAdsBody = importBody[createAdBody]

type importAdsResponse struct {
	IDs []int64 `json:"ids"`
}

// handlerImportAds serves POST /ads/import.
func handlerImportAds(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return importAdsHandler[createAdBody](importAds)
}

// handlerImportAdsV2 serves POST /v2/ads/import.
func handlerImportAdsV2(importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return importAdsHandler[createAdBodyV2](importAds)
}

func importAdsHandler[B adBody](importAds usecase.ImportAdsFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		idempotencyKey := r.Header.Get(headerIdempotencyKey)
		if len(idempotencyKey) > maxIdempotencyKeyLength {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		var body importBody[B]
		if err := decodeBody(r, &body); err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		ads := make([]usecase.ImportedAd, 0, len(body.Ads))
		for _, item := range body.Ads {
			ads = append(ads, usecase.ImportedAd(item.content()))
		}

		adIDs, err := importAds(r.Context(), usecase.ImportAdsRequest{
			OwnerID:        middleware.UserIDFromRequest(r),
			IdempotencyKey: idempotencyKey,
			Ads:            ads,
		})
		if err != nil {
			if errors.Is(err, usecase.ErrIdempotencyKeyReused) {
				rw.WriteHeader(http.StatusUnprocessableEntity)
			} else {
				rw.WriteHeader(http.StatusInternalServerError)
			}

			return
		}

		ids := make([]int64, 0, len(adIDs))
		for _, adID := range adIDs {
			ids = append(ids, int64(adID))
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(importAdsResponse{IDs: ids})
	}
}
