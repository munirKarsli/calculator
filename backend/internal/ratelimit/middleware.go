package ratelimit

import (
	"net/http"
	"strconv"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// Rate limit response headers.
const (
	LimitHeader      = "X-RateLimit-Limit"
	RemainingHeader  = "X-RateLimit-Remaining"
	RetryAfterHeader = "Retry-After"
)

// Rate limit error details returned with HTTP 429.
const (
	ExceededCode    = "rate_limit_exceeded"
	ExceededMessage = "Rate limit exceeded. Try again later."
)

// KeyFunc extracts the rate limit bucket key from a request. Returning an
// empty string selects the shared fallback bucket.
type KeyFunc func(r *http.Request) string

// Middleware returns HTTP middleware that applies the limiter per key.
//
// Every response from a rate-limited route carries X-RateLimit-Limit (the
// configured burst) and X-RateLimit-Remaining (whole tokens left after the
// request). When the bucket is empty the middleware responds with HTTP 429,
// the standard error envelope, and Retry-After in whole seconds (at least 1),
// without invoking the next handler.
//
// A nil KeyFunc, or one that returns an empty key, uses the shared fallback
// bucket, so the middleware stays safe even if no key is available.
func (l *Limiter) Middleware(keyFunc KeyFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := ""
			if keyFunc != nil {
				key = keyFunc(r)
			}
			decision := l.Allow(key)

			h := w.Header()
			h.Set(LimitHeader, strconv.Itoa(decision.Limit))
			h.Set(RemainingHeader, strconv.Itoa(decision.Remaining))
			if !decision.Allowed {
				h.Set(RetryAfterHeader, strconv.Itoa(decision.RetryAfterSeconds()))
				httpjson.WriteError(w, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
