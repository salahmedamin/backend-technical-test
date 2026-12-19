package http

import (
	"encoding/json"
	"net/http"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

type importBody[B adBody] struct {
	Ads []B `json:"ads"`
}

type importAdsBody = importBody[createAdBody]

type importAdsResponse struct {
	IDs []int64 `json:"ids"`
}

// handlerImportAds serves POST /ads/import.
func handlerImportAds(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return importAdsHandler[createAdBody](createAd)
}

// handlerImportAdsV2 serves POST /v2/ads/import.
func handlerImportAdsV2(createAd usecase.CreateAdFunc) http.HandlerFunc {
	return importAdsHandler[createAdBodyV2](createAd)
}

func importAdsHandler[B adBody](createAd usecase.CreateAdFunc) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		var body importBody[B]
		if err := decodeBody(r, &body); err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		ownerID := domain.UserID(middleware.UserIDFromRequest(r))
		ids := make([]int64, 0, len(body.Ads))

		for _, item := range body.Ads {
			ad := item.content()

			adID, err := createAd(r.Context(), usecase.CreateAdRequest{
				Title:      ad.Title,
				PriceCents: ad.PriceCents,
				PhotoURL:   ad.PhotoURL,
				OwnerID:    ownerID,
			})
			if err != nil {
				rw.WriteHeader(http.StatusInternalServerError)
				return
			}

			ids = append(ids, int64(adID))
		}

		rw.Header().Set("Content-Type", "application/json")
		rw.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(rw).Encode(importAdsResponse{IDs: ids})
	}
}
