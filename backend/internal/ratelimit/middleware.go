package ratelimit

import (
	"net"
	"net/http"
	"strconv"
	"strings"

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

// unknownClientIP is the bucket key used when a request has no usable remote
// address.
const unknownClientIP = "unknown"

// ClientIP returns the bucket key for the direct client that sent r: the host
// part of r.RemoteAddr with any port stripped. It falls back to the trimmed
// RemoteAddr when the address is not in host:port form (for example a bare
// IPv4 or IPv6 address), and returns "unknown" when RemoteAddr is empty.
//
// ClientIP deliberately ignores forwarding headers such as X-Forwarded-For,
// X-Real-IP, and Forwarded: those are client-controlled and would let a caller
// forge its identity to bypass the limit. The returned value is therefore the
// IP of the direct TCP peer. When the API runs behind a reverse proxy that
// terminates connections, all requests share the proxy's address; in that
// deployment, rate limit at the edge (or have a trusted proxy rewrite the
// connection address) rather than trusting forwarding headers.
func ClientIP(r *http.Request) string {
	if r == nil {
		return unknownClientIP
	}
	addr := strings.TrimSpace(r.RemoteAddr)
	if addr == "" {
		return unknownClientIP
	}
	if host, _, err := net.SplitHostPort(addr); err == nil && host != "" {
		return host
	}
	return addr
}

// Middleware returns HTTP middleware that applies the limiter per key. A nil
// keyFunc defaults to ClientIP, so rate limiting is per client IP unless the
// caller supplies a custom key.
//
// Every response from a rate-limited route carries X-RateLimit-Limit (the
// bucket capacity) and X-RateLimit-Remaining (whole tokens left after the
// request). When the bucket is empty the middleware responds with HTTP 429,
// the standard JSON error envelope, and Retry-After in whole seconds (at least
// 1), without invoking the next handler.
//
// A keyFunc that returns an empty string selects the shared fallback bucket.
func (l *Limiter) Middleware(keyFunc KeyFunc) func(http.Handler) http.Handler {
	if keyFunc == nil {
		keyFunc = ClientIP
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			decision := l.Allow(keyFunc(r))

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
