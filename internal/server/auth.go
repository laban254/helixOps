package server

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

// BearerAuth requires `Authorization: Bearer <token>` on every request it wraps.
// The comparison is constant-time. An empty token disables the check; the server logs a
// warning at startup in that case, because an open webhook lets anyone trigger LLM spend.
func BearerAuth(token string) func(http.Handler) http.Handler {
	want := []byte(token)
	return func(next http.Handler) http.Handler {
		if token == "" {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			got, ok := strings.CutPrefix(header, "Bearer ")
			if !ok || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), want) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
