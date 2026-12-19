package http

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

// listAdsItem is the v1 representation of an ad, with a price in cents.
type listAdsItem struct {
	ID         int64     `json:"id"`
	Title      string    `json:"title"`
	PriceCents int64     `json:"price_cents"`
	PhotoURL   string    `json:"photo_url"`
	UserID     string    `json:"user_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// listAdsItemV2 is the v2 representation of an ad, with a price in euros.
type listAdsItemV2 struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Price     price     `json:"price"`
	PhotoURL  string    `json:"photo_url"`
	UserID    string    `json:"user_id"`
	CreatedAt time.Time `json:"created_at"`
}

type adsResponse[I any] struct {
	Ads []I `json:"ads"`
}

type listAdsResponse = adsResponse[listAdsItem]

// priceFilter describes how a version of the API exposes the price filters.
type priceFilter struct {
	minParam string
	maxParam string
	// toCents reads the value of a parameter.
	toCents func(raw string) (int64, error)
}

// bounds returns the price range requested by the caller, in cents. A missing bound is 0.
func (f priceFilter) bounds(q url.Values) (minCents, maxCents int64, err error) {
	if raw := q.Get(f.minParam); raw != "" {
		if minCents, err = f.toCents(raw); err != nil {
			return 0, 0, fmt.Errorf("invalid %s: %w", f.minParam, err)
		}
	}

	if raw := q.Get(f.maxParam); raw != "" {
		if maxCents, err = f.toCents(raw); err != nil {
			return 0, 0, fmt.Errorf("invalid %s: %w", f.maxParam, err)
		}
	}

	return minCents, maxCents, nil
}

func adToListAdsItem(a domain.Ad) listAdsItem {
	return listAdsItem{
		ID:         int64(a.ID),
		Title:      a.Title,
		PriceCents: a.Price,
		PhotoURL:   a.PhotoURL,
		UserID:     a.UserID.String(),
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

func adToListAdsItemV2(a domain.Ad) listAdsItemV2 {
	return listAdsItemV2{
		ID:        int64(a.ID),
		Title:     a.Title,
		Price:     price(a.Price),
		PhotoURL:  a.PhotoURL,
		UserID:    a.UserID.String(),
		CreatedAt: a.CreatedAt.UTC(),
	}
}

// handlerListAds serves GET /ads.
func handlerListAds(listAds usecase.ListAdsFunc) http.HandlerFunc {
	return listAdsHandler(listAds, adToListAdsItem, priceFilter{
		minParam: "min_price_cents",
		maxParam: "max_price_cents",
		toCents:  func(raw string) (int64, error) { return strconv.ParseInt(raw, 10, 64) },
	})
}

// handlerListAdsV2 serves GET /v2/ads.
func handlerListAdsV2(listAds usecase.ListAdsFunc) http.HandlerFunc {
	return listAdsHandler(listAds, adToListAdsItemV2, priceFilter{
		minParam: "min_price",
		maxParam: "max_price",
		toCents: func(raw string) (int64, error) {
			p, err := parsePrice(raw)
			return int64(p), err
		},
	})
}

func listAdsHandler[I any](listAds usecase.ListAdsFunc, toItem func(domain.Ad) I, prices priceFilter) http.HandlerFunc {
	return func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		minCents, maxCents, err := prices.bounds(q)
		if err != nil {
			rw.WriteHeader(http.StatusBadRequest)
			return
		}

		ads, err := listAds(r.Context(), usecase.ListAdsRequest{
			Title:         q.Get("title"),
			OwnerID:       domain.UserID(q.Get("user_id")),
			MinPriceCents: minCents,
			MaxPriceCents: maxCents,
		})
		if err != nil {
			rw.WriteHeader(http.StatusInternalServerError)
			return
		}

		items := make([]I, 0, len(ads))
		for _, a := range ads {
			items = append(items, toItem(a))
		}

		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(adsResponse[I]{Ads: items})
	}
}
