package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.mpi-internal.com/leboncoin/backend-hiring-assessment/common/model"
)

func TestRequireAuth(t *testing.T) {
	// serve returns the status of a request, and the user received by the protected handler.
	serve := func(authorization string) (int, model.UserID) {
		var received model.UserID
		handler := RequireAuth(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			received = UserIDFromRequest(r)
			rw.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.Header.Set("Authorization", authorization)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		return rec.Code, received
	}

	t.Run("accepts a user ID", func(t *testing.T) {
		for authorization, want := range map[string]model.UserID{
			"00000000-0000-0000-0000-000000000001":   "00000000-0000-0000-0000-000000000001",
			"ABCDEF00-0000-0000-0000-00000000000a":   "ABCDEF00-0000-0000-0000-00000000000a",
			" 00000000-0000-0000-0000-000000000001 ": "00000000-0000-0000-0000-000000000001",
		} {
			status, received := serve(authorization)

			assert.Equal(t, http.StatusOK, status, authorization)
			assert.Equal(t, want, received)
		}
	})

	t.Run("rejects anything else", func(t *testing.T) {
		for _, authorization := range []string{
			"",
			" ",
			"hello",
			"00000000000000000000000000000001",
			"00000000-0000-0000-0000-00000000000g",
			"00000000-0000-0000-0000-0000000000012",
			"Bearer 00000000-0000-0000-0000-000000000001",
			"00000000-0000-0000-0000-000000000001'; DROP TABLE ads; --",
		} {
			status, received := serve(authorization)

			assert.Equal(t, http.StatusUnauthorized, status, authorization)
			assert.Empty(t, received, "the handler should not be called")
		}
	})
}
