package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

const testUserID = "00000000-0000-0000-0000-000000000042"

// request sends an authenticated request through the real router.
func request(usecases Usecases, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", testUserID)

	rec := httptest.NewRecorder()
	NewRouter(usecases).ServeHTTP(rec, req)

	return rec
}

var versionedAd = domain.Ad{
	ID:        42,
	Title:     "bike",
	Price:     1999,
	PhotoURL:  "https://example.com/bike.jpg",
	UserID:    "user-1",
	CreatedAt: time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC),
}

const (
	versionedAdV1 = `{"id":42,"title":"bike","price_cents":1999,"photo_url":"https://example.com/bike.jpg","user_id":"user-1","created_at":"2024-01-15T10:00:00Z"}`
	versionedAdV2 = `{"id":42,"title":"bike","price":19.99,"photo_url":"https://example.com/bike.jpg","user_id":"user-1","created_at":"2024-01-15T10:00:00Z"}`

	versionedAdDetailsV1 = `{"id":42,"title":"bike","price_cents":1999,"photo_url":"https://example.com/bike.jpg","user_id":"user-1","username":"alice","created_at":"2024-01-15T10:00:00Z"}`
	versionedAdDetailsV2 = `{"id":42,"title":"bike","price":19.99,"photo_url":"https://example.com/bike.jpg","user_id":"user-1","username":"alice","created_at":"2024-01-15T10:00:00Z"}`
)

func TestVersions_GetAd(t *testing.T) {
	usecases := Usecases{GetAd: func(context.Context, domain.AdID) (usecase.AdDetails, error) {
		return usecase.AdDetails{Ad: versionedAd, Username: "alice"}, nil
	}}

	assert.Equal(t, versionedAdDetailsV1+"\n", request(usecases, http.MethodGet, "/ads/42", "").Body.String())
	assert.Equal(t, versionedAdDetailsV2+"\n", request(usecases, http.MethodGet, "/v2/ads/42", "").Body.String())
}

func TestVersions_ListAds(t *testing.T) {
	var received usecase.ListAdsRequest
	usecases := Usecases{ListAds: func(_ context.Context, req usecase.ListAdsRequest) ([]domain.Ad, error) {
		received = req
		return []domain.Ad{versionedAd}, nil
	}}
	want := usecase.ListAdsRequest{Title: "bike", OwnerID: "user-3", MinPriceCents: 1050, MaxPriceCents: 50000}

	t.Run("v1 works in cents", func(t *testing.T) {
		rec := request(usecases, http.MethodGet, "/ads?title=bike&user_id=user-3&min_price_cents=1050&max_price_cents=50000", "")

		assert.Equal(t, `{"ads":[`+versionedAdV1+"]}\n", rec.Body.String())
		assert.Equal(t, want, received)
	})

	t.Run("v2 works in euros", func(t *testing.T) {
		rec := request(usecases, http.MethodGet, "/v2/ads?title=bike&user_id=user-3&min_price=10.50&max_price=500", "")

		assert.Equal(t, `{"ads":[`+versionedAdV2+"]}\n", rec.Body.String())
		assert.Equal(t, want, received)
	})

	t.Run("v2 rejects invalid prices", func(t *testing.T) {
		for _, query := range []string{"min_price=abc", "max_price=abc", "min_price=1.999"} {
			assert.Equal(t, http.StatusBadRequest, request(usecases, http.MethodGet, "/v2/ads?"+query, "").Code, query)
		}
	})
}

func TestVersions_CreateAd(t *testing.T) {
	var received usecase.CreateAdRequest
	usecases := Usecases{CreateAd: func(_ context.Context, req usecase.CreateAdRequest) (domain.AdID, error) {
		received = req
		return 7, nil
	}}

	for path, body := range map[string]string{
		"/ads":    `{"title":"bike","price_cents":1999,"photo_url":"p"}`,
		"/v2/ads": `{"title":"bike","price":19.99,"photo_url":"p"}`,
	} {
		received = usecase.CreateAdRequest{}
		rec := request(usecases, http.MethodPost, path, body)

		assert.Equal(t, http.StatusCreated, rec.Code, path)
		assert.Equal(t, "{\"id\":7}\n", rec.Body.String(), path)
		assert.Equal(t, usecase.CreateAdRequest{Title: "bike", PriceCents: 1999, PhotoURL: "p", OwnerID: testUserID}, received, path)
	}

	t.Run("each version rejects the price field of the other", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, request(usecases, http.MethodPost, "/ads", `{"price":19.99}`).Code)
		assert.Equal(t, http.StatusBadRequest, request(usecases, http.MethodPost, "/v2/ads", `{"price_cents":1999}`).Code)
	})
}

func TestVersions_ImportAds(t *testing.T) {
	var received usecase.ImportAdsRequest
	usecases := Usecases{ImportAds: func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
		received = req
		return []domain.AdID{1, 2}, nil
	}}

	for path, body := range map[string]string{
		"/ads/import":    `{"ads":[{"title":"bike","price_cents":1999,"photo_url":"p"},{"title":"car","price_cents":200000,"photo_url":"q"}]}`,
		"/v2/ads/import": `{"ads":[{"title":"bike","price":19.99,"photo_url":"p"},{"title":"car","price":2000,"photo_url":"q"}]}`,
	} {
		received = usecase.ImportAdsRequest{}
		rec := request(usecases, http.MethodPost, path, body)

		assert.Equal(t, http.StatusCreated, rec.Code, path)
		assert.Equal(t, "{\"ids\":[1,2]}\n", rec.Body.String(), path)
		assert.Equal(t, usecase.ImportAdsRequest{OwnerID: testUserID, Ads: []usecase.ImportedAd{
			{Title: "bike", PriceCents: 1999, PhotoURL: "p"},
			{Title: "car", PriceCents: 200000, PhotoURL: "q"},
		}}, received, path)
	}
}

func TestVersions_DeleteAd(t *testing.T) {
	usecases := Usecases{DeleteAd: func(context.Context, usecase.DeleteAdRequest) error { return nil }}

	assert.Equal(t, http.StatusNoContent, request(usecases, http.MethodDelete, "/v2/ads/42", "").Code)
}

func TestVersions_WritesRequireAuth(t *testing.T) {
	for _, route := range []string{"POST /v2/ads", "POST /v2/ads/import", "DELETE /v2/ads/42"} {
		method, path, _ := strings.Cut(route, " ")
		rec := httptest.NewRecorder()
		NewRouter(Usecases{}).ServeHTTP(rec, httptest.NewRequest(method, path, nil))

		assert.Equal(t, http.StatusUnauthorized, rec.Code, route)
	}
}
