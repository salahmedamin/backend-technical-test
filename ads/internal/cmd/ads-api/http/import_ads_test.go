package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/domain"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/middleware"
)

func newImportAdsServer(fn usecase.ImportAdsFunc) *httptest.Server {
	mux := http.NewServeMux()
	mux.Handle("POST /ads/import", middleware.RequireAuth(handlerImportAds(fn)))
	return httptest.NewServer(mux)
}

func TestHandlerImportAds(t *testing.T) {
	notCalled := func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) {
		t.Error("usecase should not be called")
		return nil, nil
	}

	t.Run("returns 201 with all generated IDs on success", func(t *testing.T) {
		var received usecase.ImportAdsRequest
		srv := newImportAdsServer(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = req
			return []domain.AdID{10, 11}, nil
		})
		defer srv.Close()

		body := importAdsBody{Ads: []createAdBody{
			{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
			{Title: "scooter", PriceCents: 8000, PhotoURL: "https://example.com/scooter.jpg"},
		}}
		resp := postJSON(t, srv.URL+"/ads/import", body, testUserID)
		defer resp.Body.Close()

		assert.Equal(t, http.StatusCreated, resp.StatusCode)

		var got importAdsResponse
		require.NoError(t, json.NewDecoder(resp.Body).Decode(&got))
		assert.Equal(t, []int64{10, 11}, got.IDs)
		assert.Equal(t, usecase.ImportAdsRequest{
			OwnerID: testUserID,
			Ads: []usecase.ImportedAd{
				{Title: "bike", PriceCents: 5000, PhotoURL: "https://example.com/bike.jpg"},
				{Title: "scooter", PriceCents: 8000, PhotoURL: "https://example.com/scooter.jpg"},
			},
		}, received)
	})

	t.Run("returns 201 with empty IDs when body has no ads", func(t *testing.T) {
		rec := request(Usecases{ImportAds: func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) {
			return nil, nil
		}}, http.MethodPost, "/ads/import", `{"ads":[]}`)

		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "{\"ids\":[]}\n", rec.Body.String())
	})

	t.Run("forwards the idempotency key", func(t *testing.T) {
		var received string
		handler := handlerImportAds(func(_ context.Context, req usecase.ImportAdsRequest) ([]domain.AdID, error) {
			received = req.IdempotencyKey
			return nil, nil
		})

		req := httptest.NewRequest(http.MethodPost, "/ads/import", strings.NewReader(`{"ads":[]}`))
		req.Header.Set("Idempotency-Key", "key-1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Equal(t, "key-1", received)
	})

	t.Run("returns 400 when the idempotency key is too long", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/ads/import", strings.NewReader(`{"ads":[]}`))
		req.Header.Set("Idempotency-Key", strings.Repeat("k", 256))
		rec := httptest.NewRecorder()
		handlerImportAds(notCalled).ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		srv := newImportAdsServer(notCalled)
		defer srv.Close()

		resp := postJSON(t, srv.URL+"/ads/import", importAdsBody{}, "")
		defer resp.Body.Close()

		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("returns 400 on invalid body", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, request(Usecases{ImportAds: notCalled}, http.MethodPost, "/ads/import", "").Code)
	})

	t.Run("maps usecase errors", func(t *testing.T) {
		for want, err := range map[int]error{
			http.StatusUnprocessableEntity: usecase.ErrIdempotencyKeyReused,
			http.StatusInternalServerError: errors.New("db down"),
		} {
			rec := request(Usecases{ImportAds: func(context.Context, usecase.ImportAdsRequest) ([]domain.AdID, error) {
				return nil, err
			}}, http.MethodPost, "/ads/import", `{"ads":[{"title":"bike"}]}`)

			assert.Equal(t, want, rec.Code)
		}
	})
}
