package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// CORS policy values. ExposeHeaders makes the rate limit and request metadata
// readable by cross-origin browser clients; without it, Retry-After on a 429
// is hidden from fetch(), so the UI cannot show a precise retry hint.
const (
	corsAllowMethods  = "GET, POST, OPTIONS"
	corsAllowHeaders  = "Content-Type, X-API-Key"
	corsExposeHeaders = "Retry-After, X-RateLimit-Limit, X-RateLimit-Remaining, X-Request-Id"
	corsMaxAge        = "600"
)

// RequestID assigns each request an ID and echoes it in the X-Request-Id
// response header. An incoming X-Request-Id is preserved; otherwise chi
// generates one. The ID is stored in the request context for logging.
func RequestID(next http.Handler) http.Handler {
	return chimiddleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := chimiddleware.GetReqID(r.Context()); id != "" {
			w.Header().Set(chimiddleware.RequestIDHeader, id)
		}
		next.ServeHTTP(w, r)
	}))
}

// RequestLogger returns middleware that logs one structured line per request
// after it has been handled, including the response status and request ID.
// Only routing metadata is logged: never headers or query strings, so the API
// key cannot end up in logs.
func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &responseRecorder{ResponseWriter: w}

			next.ServeHTTP(rec, r)

			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			logger.Info("http request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"bytes", rec.bytes,
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", chimiddleware.GetReqID(r.Context()),
				"remote_addr", r.RemoteAddr,
			)
		})
	}
}

// CORS returns middleware that allows cross-origin requests from the given
// exact origins. A "*" entry allows any origin. The request's Origin is always
// echoed in Access-Control-Allow-Origin (never "*"), and Vary: Origin is set
// so caches stay correct.
//
// A preflight request (OPTIONS with Origin and Access-Control-Request-Method)
// from an allowed origin is answered with 204 and the CORS policy headers
// without reaching auth, rate limiting, or handlers. Allowed actual responses
// (including 401, 429, 404, 405, and 500) also expose Retry-After and the rate
// limit headers so browser clients can read them. Requests from other origins
// are passed through untouched, without CORS headers, so normal routing, auth,
// and error responses still apply.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowAll := false
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origin = strings.TrimSpace(origin)
		switch {
		case origin == "":
		case origin == "*":
			allowAll = true
		default:
			allowed[origin] = struct{}{}
		}
	}
	isAllowed := func(origin string) bool {
		if origin == "" {
			return false
		}
		if allowAll {
			return true
		}
		_, ok := allowed[origin]
		return ok
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if !isAllowed(origin) {
				next.ServeHTTP(w, r)
				return
			}

			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")

			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", corsAllowMethods)
				h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
				h.Set("Access-Control-Max-Age", corsMaxAge)
				w.WriteHeader(http.StatusNoContent)
				return
			}

			h.Set("Access-Control-Expose-Headers", corsExposeHeaders)
			next.ServeHTTP(w, r)
		})
	}
}

// Recoverer returns middleware that turns a panic in a downstream handler
// into the standard 500 JSON envelope without leaking panic details to the
// client. The panic value and stack trace are logged. If the handler already
// started the response, only logging is possible and the response is left
// as-is.
func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rec := &responseRecorder{ResponseWriter: w}
			defer func() {
				p := recover()
				if p == nil {
					return
				}
				logger.Error("panic recovered",
					"panic", p,
					"stack", string(debug.Stack()),
					"method", r.Method,
					"path", r.URL.Path,
					"request_id", chimiddleware.GetReqID(r.Context()),
				)
				if !rec.wroteHeader {
					httpjson.WriteError(rec, http.StatusInternalServerError, internalErrorCode, internalErrorMessage)
				}
			}()
			next.ServeHTTP(rec, r)
		})
	}
}

// responseRecorder captures the status code and response size for logging and
// lets the recoverer tell whether a response has already been started.
type responseRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int
	wroteHeader bool
}

// WriteHeader records the status and forwards it to the underlying writer.
// Repeat calls are ignored, matching net/http's own behavior.
func (r *responseRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

// Write records the payload size, sending an implicit 200 status if needed.
func (r *responseRecorder) Write(b []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
