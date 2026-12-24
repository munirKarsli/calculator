// Package httpapi wires the HTTP router, middleware, and handlers for the
// calculator API.
package httpapi

import (
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/munirkarsli/calculator/backend/internal/auth"
	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

// Routing and fallback error details.
const (
	notFoundCode            = "not_found"
	notFoundMessage         = "Resource not found"
	methodNotAllowedCode    = "method_not_allowed"
	methodNotAllowedMessage = "Method not allowed"
	internalErrorCode       = "internal_error"
	internalErrorMessage    = "Internal server error"
)

// Options configures the HTTP router. Limiter is required; Logger defaults to
// slog.Default(). An empty APIKey makes protected routes reject every request.
type Options struct {
	APIKey         string
	Limiter        *ratelimit.Limiter
	AllowedOrigins []string
	Logger         *slog.Logger
}

// NewRouter returns the root HTTP handler with the full middleware stack:
//
//	RequestID -> request logging -> CORS -> panic recovery -> routes
//
// Routes under /api/v1 additionally run API key authentication before rate
// limiting. GET /healthz is public and exempt from rate limiting. The
// calculator endpoint is POST /api/v1/calculate; GET /api/v1/ping is a
// protected connectivity probe.
func NewRouter(opts Options) http.Handler {
	if opts.Limiter == nil {
		panic("httpapi: Options.Limiter is required")
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	r := chi.NewRouter()
	r.Use(
		RequestID,
		RequestLogger(logger),
		CORS(opts.AllowedOrigins),
		Recoverer(logger),
	)

	// Registered before routes so mounted subrouters inherit the JSON errors.
	r.NotFound(notFoundHandler)
	allowedMethods := make(map[string]string)
	r.MethodNotAllowed(methodNotAllowedHandler(allowedMethods))

	r.Get("/healthz", handleHealth)

	r.Route("/api/v1", func(r chi.Router) {
		// Auth runs before rate limiting: only authenticated requests are
		// charged against a bucket, and buckets are keyed by the API key.
		r.Use(
			auth.Middleware(opts.APIKey),
			opts.Limiter.Middleware(rateLimitKey),
		)
		r.Get("/ping", handlePing)
		r.Post("/calculate", handleCalculate(logger))
	})

	// The custom 405 handler cannot see chi's internal allowed-method list, so
	// derive it from the routes registered above. This keeps the Allow header
	// accurate as routes are added and is populated before the router serves.
	recordAllowedMethods(r, allowedMethods)

	return r
}

// rateLimitKey keys rate limit buckets by the authenticated API key. The auth
// middleware always runs first on protected routes; returning "" falls back to
// the limiter's shared bucket if a request ever reaches the limiter unauthed.
func rateLimitKey(r *http.Request) string {
	key, _ := auth.APIKeyFromContext(r.Context())
	return key
}

// notFoundHandler writes the JSON 404 envelope.
func notFoundHandler(w http.ResponseWriter, _ *http.Request) {
	httpjson.WriteError(w, http.StatusNotFound, notFoundCode, notFoundMessage)
}

// recordAllowedMethods fills allowed with the Allow header value for each
// registered route pattern, e.g. "/healthz" -> "GET". chi only adds Allow to
// its default 405 response, which this package replaces to return the JSON
// error envelope; RFC 9110 requires 405 responses to advertise allowed methods.
func recordAllowedMethods(routes chi.Routes, allowed map[string]string) {
	methodsByPattern := make(map[string][]string)
	_ = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		methodsByPattern[route] = append(methodsByPattern[route], method)
		return nil
	})
	for pattern, methods := range methodsByPattern {
		sort.Strings(methods)
		allowed[pattern] = strings.Join(methods, ", ")
	}
}

// methodNotAllowedHandler returns the JSON 405 handler. It sets Allow from the
// route table: chi's route pattern is used when available, with the request
// path as a fallback for methods chi does not recognise. An empty Allow is
// omitted rather than advertised incorrectly.
func methodNotAllowedHandler(allowedMethods map[string]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		allow, ok := allowedMethods[chi.RouteContext(r.Context()).RoutePattern()]
		if !ok {
			allow, ok = allowedMethods[r.URL.Path]
		}
		if ok {
			w.Header().Set("Allow", allow)
		}
		httpjson.WriteError(w, http.StatusMethodNotAllowed, methodNotAllowedCode, methodNotAllowedMessage)
	}
}
