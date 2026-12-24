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
	"github.com/munirkarsli/calculator/backend/internal/resultcache"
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

// Options configures the HTTP router. Limiter and Cache are required; Logger
// defaults to slog.Default(). An empty APIKey makes protected routes reject
// every request.
type Options struct {
	APIKey         string
	Limiter        *ratelimit.Limiter
	Cache          *resultcache.Cache
	AllowedOrigins []string
	Logger         *slog.Logger
}

// NewRouter returns the root HTTP handler with the full middleware stack:
//
//	RequestID -> request logging -> CORS -> panic recovery -> routes
//
// Routes under /api/v1 additionally run API key authentication before per-
// client-IP rate limiting. GET /healthz is public and exempt from both. The
// calculator endpoint is POST /api/v1/calculate; GET /api/v1/ping is a
// protected connectivity probe.
//
// NewRouter panics if Limiter or Cache is nil: both are process-wide,
// stateful dependencies that the composition root must supply explicitly.
func NewRouter(opts Options) http.Handler {
	if opts.Limiter == nil {
		panic("httpapi: Options.Limiter is required")
	}
	if opts.Cache == nil {
		panic("httpapi: Options.Cache is required")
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

	// /health is the canonical public liveness endpoint (and what Docker and
	// Cloud Run checks use). /healthz is kept as a local/legacy alias, but
	// Google's Cloud Run front end intercepts the exact /healthz path before it
	// reaches the container, so deployments must use /health externally.
	r.Get("/health", handleHealth)
	r.Get("/healthz", handleHealth)

	r.Route("/api/v1", func(r chi.Router) {
		// Auth runs before rate limiting: only authenticated requests are
		// charged against a bucket. Buckets are keyed by the direct client IP
		// (ratelimit.ClientIP), so each client gets an independent quota.
		r.Use(
			auth.Middleware(opts.APIKey),
			opts.Limiter.Middleware(ratelimit.ClientIP),
		)
		r.Get("/ping", handlePing)
		r.Post("/calculate", handleCalculate(logger, opts.Cache))
	})

	// The custom 405 handler cannot see chi's internal allowed-method list, so
	// derive it from the routes registered above. This keeps the Allow header
	// accurate as routes are added and is populated before the router serves.
	recordAllowedMethods(r, allowedMethods)

	return r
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
