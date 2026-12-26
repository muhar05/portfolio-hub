package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/muhar05/portfolio-hub/internal/transport/http/handler"
)

// APIKeyAuth protects admin endpoints using constant-time comparison on X-API-Key.
func APIKeyAuth(expectedKey string) func(http.Handler) http.Handler {
	expected := []byte(expectedKey)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			provided := []byte(r.Header.Get("X-API-Key"))
			if len(provided) == 0 || subtle.ConstantTimeCompare(provided, expected) != 1 {
				handler.WriteError(w, http.StatusUnauthorized, "unauthorized: invalid or missing API key")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
