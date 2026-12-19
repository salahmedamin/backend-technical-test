package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	adsdao "github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/dao"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/ads/internal/cmd/ads-api/usecase"
)

func TestHandlerDeleteAd(t *testing.T) {
	serve := func(fn usecase.DeleteAdFunc, path, userID string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodDelete, path, nil)
		if userID != "" {
			req.Header.Set("Authorization", userID)
		}

		rec := httptest.NewRecorder()
		NewRouter(Usecases{DeleteAd: fn}).ServeHTTP(rec, req)

		return rec
	}

	t.Run("maps the usecase result to a status", func(t *testing.T) {
		for name, tc := range map[string]struct {
			err  error
			want int
		}{
			"deleted":          {nil, http.StatusNoContent},
			"not found":        {fmt.Errorf("wrapped: %w", adsdao.ErrNotFound), http.StatusNotFound},
			"not the owner":    {fmt.Errorf("wrapped: %w", usecase.ErrNotOwner), http.StatusForbidden},
			"unexpected error": {errors.New("db down"), http.StatusInternalServerError},
		} {
			t.Run(name, func(t *testing.T) {
				var received usecase.DeleteAdRequest
				rec := serve(func(_ context.Context, req usecase.DeleteAdRequest) error {
					received = req
					return tc.err
				}, "/ads/42", testUserID)

				assert.Equal(t, tc.want, rec.Code)
				assert.Equal(t, usecase.DeleteAdRequest{AdID: 42, UserID: testUserID}, received)
			})
		}
	})

	notCalled := func(context.Context, usecase.DeleteAdRequest) error {
		t.Error("usecase should not be called")
		return nil
	}

	t.Run("returns 401 when Authorization header is missing", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, serve(notCalled, "/ads/42", "").Code)
	})

	t.Run("returns 400 when adID is not a number", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, serve(notCalled, "/ads/abc", testUserID).Code)
	})
}
