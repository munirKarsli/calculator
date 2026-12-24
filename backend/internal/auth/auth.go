// Package auth provides API key authentication middleware for the HTTP API.
package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// HeaderName is the request header that carries the API key.
const HeaderName = "X-API-Key"

// Unauthorized error details. The code and message are identical for missing
// and invalid keys so responses do not reveal which case occurred.
const (
	UnauthorizedCode    = "unauthorized"
	UnauthorizedMessage = "Missing or invalid API key"
)

// contextKey is the unexported context key type for the authenticated API key.
type contextKey struct{}

// WithAPIKey returns a copy of ctx carrying the authenticated API key.
func WithAPIKey(ctx context.Context, key string) context.Context {
	return context.WithValue(ctx, contextKey{}, key)
}

// APIKeyFromContext returns the authenticated API key stored in ctx. The
// boolean is false when no key is present or the stored key is empty.
func APIKeyFromContext(ctx context.Context) (string, bool) {
	key, ok := ctx.Value(contextKey{}).(string)
	return key, ok && key != ""
}

// Middleware returns middleware that authenticates requests against apiKey
// using the X-API-Key header. On success the presented key is stored in the
// request context; on failure the request receives the shared 401 response.
//
// Keys are compared as SHA-256 digests with subtle.ConstantTimeCompare so
// neither the contents nor the length of the configured key leak through
// timing. An empty configured key fails closed and rejects every request.
func Middleware(apiKey string) func(http.Handler) http.Handler {
	expected := sha256.Sum256([]byte(apiKey))
	configured := apiKey != ""

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			presented := r.Header.Get(HeaderName)
			got := sha256.Sum256([]byte(presented))
			// The comparison always runs, even for an empty header, so the
			// work done does not depend on which failure case occurred.
			match := subtle.ConstantTimeCompare(expected[:], got[:]) == 1
			if !configured || presented == "" || !match {
				httpjson.WriteError(w, http.StatusUnauthorized, UnauthorizedCode, UnauthorizedMessage)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithAPIKey(r.Context(), presented)))
		})
	}
}
