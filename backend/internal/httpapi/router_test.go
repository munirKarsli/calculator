package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

// TestHealthCanonicalPath pins the public canonical health endpoint used by
// Docker/Cloud Run checks, while /healthz remains a local alias.
func TestHealthCanonicalPath(t *testing.T) {
	env := newTestEnv(t, 1, time.Minute)

	for _, path := range []string{"/health", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			rec := doRequest(env.handler, http.MethodGet, path, map[string]string{
				"X-API-Key": "wrong-key",
				"Origin":    testOrigins[0],
			})
			wantJSONBody(t, rec, `{"status":"ok"}`)
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s %s = %q, want empty (public, not rate limited)", path, ratelimit.LimitHeader, got)
			}
			assertCORSAllowed(t, rec, testOrigins[0])
		})
	}

	// Only GET is registered for health endpoints; 405 advertises Allow.
	rec := doRequest(env.handler, http.MethodPost, "/health", nil)
	decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	if got := rec.Header().Get("Allow"); got != "GET" {
		t.Errorf("POST /health Allow = %q, want GET", got)
	}
}

func TestHealthz(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	t.Run("public and not rate limited", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
			t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
		}
		wantJSONBody(t, rec, `{"status":"ok"}`)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s = %q on /healthz, want empty (not rate limited)", ratelimit.LimitHeader, got)
		}
	})

	t.Run("ignores API key header", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{"X-API-Key": "wrong-key"})
		if rec.Code != http.StatusOK {
			t.Errorf("status = %d, want 200 for public health check", rec.Code)
		}
	})
}

func TestPingAuth(t *testing.T) {
	// Limit 2 so the valid request's rate-limit headers are observable.
	env := newTestEnv(t, 2, time.Minute)

	invalid := []struct {
		name    string
		headers map[string]string
	}{
		{name: "missing key", headers: nil},
		{name: "empty key", headers: map[string]string{"X-API-Key": ""}},
		{name: "wrong key", headers: map[string]string{"X-API-Key": "wrong-key"}},
		{name: "key prefix", headers: map[string]string{"X-API-Key": "test-api"}},
		{name: "wrong-case key value", headers: map[string]string{"X-API-Key": strings.ToUpper(testAPIKey)}},
	}

	var firstBody string
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", tt.headers)
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			if rec.Body.Len() == 0 {
				t.Fatal("401 body is empty")
			}
			// Auth runs before rate limiting: rejected requests never see
			// rate limit headers and never consume tokens.
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
			}
			if firstBody == "" {
				firstBody = rec.Body.String()
			} else if got := rec.Body.String(); got != firstBody {
				t.Errorf("401 body = %q, want identical to missing-key body %q", got, firstBody)
			}
		})
	}

	t.Run("valid key", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
			t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
		}
		wantJSONBody(t, rec, `{"message":"pong"}`)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
			t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "2")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}
	})
}

func TestPingRateLimit(t *testing.T) {
	// Limit of 2 requests per 4 seconds: capacity 2, refilling one token every
	// 2 seconds.
	env := newTestEnv(t, 2, 4*time.Second)
	const origin = "http://localhost:5173"
	headers := map[string]string{"X-API-Key": testAPIKey, "Origin": origin}

	// Failed auth must not consume tokens (auth runs before the limiter).
	for i := 0; i < 5; i++ {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{
			"X-API-Key": "wrong-key",
			"Origin":    origin,
		})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	}

	// The first two authenticated requests drain the burst.
	for i, wantRemaining := range []string{"1", "0"} {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", headers)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200; body = %s", i+1, rec.Code, rec.Body.String())
		}
		wantJSONBody(t, rec, `{"message":"pong"}`)
		assertCORSExposes(t, rec)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
			t.Errorf("request %d: %s = %q, want %q", i+1, ratelimit.LimitHeader, got, "2")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != wantRemaining {
			t.Errorf("request %d: %s = %q, want %q", i+1, ratelimit.RemainingHeader, got, wantRemaining)
		}
		if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "" {
			t.Errorf("request %d: %s = %q on allow, want empty", i+1, ratelimit.RetryAfterHeader, got)
		}
	}

	// The third request in the same instant is denied with the full contract:
	// JSON envelope, Retry-After, rate limit headers, and CORS on the error.
	rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", headers)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
		t.Errorf("429: %s = %q, want %q", ratelimit.LimitHeader, got, "2")
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("429: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}
	// One token at 0.5 tokens/sec takes 2 seconds; the header is whole seconds >= 1.
	if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "2" {
		t.Errorf("429: %s = %q, want %q", ratelimit.RetryAfterHeader, got, "2")
	}
	assertCORSAllowed(t, rec, origin)
	// Browsers may only read Retry-After cross-origin when it is exposed.
	assertCORSExposes(t, rec)

	// After the refill window the key is allowed again.
	env.clock.Advance(2 * time.Second)
	rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("after refill: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("after refill: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}

	// The refilled token is now spent, so an immediate follow-up is denied.
	rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", headers)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "2" {
		t.Errorf("second 429: %s = %q, want %q", ratelimit.RetryAfterHeader, got, "2")
	}
}

func TestCORSPreflight(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	for _, origin := range testOrigins {
		t.Run(origin, func(t *testing.T) {
			rec := doRequest(env.handler, http.MethodOptions, "/api/v1/ping", map[string]string{
				"Origin":                         origin,
				"Access-Control-Request-Method":  "GET",
				"Access-Control-Request-Headers": "content-type, x-api-key",
			})

			if rec.Code != http.StatusNoContent {
				t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
			}
			if rec.Body.Len() != 0 {
				t.Errorf("body = %q, want empty", rec.Body.String())
			}
			assertCORSAllowed(t, rec, origin)

			wantHeaders := map[string]string{
				"Access-Control-Allow-Methods": "GET, POST, OPTIONS",
				"Access-Control-Allow-Headers": "Content-Type, X-API-Key",
				"Access-Control-Max-Age":       "600",
			}
			for name, want := range wantHeaders {
				if got := rec.Header().Get(name); got != want {
					t.Errorf("%s = %q, want %q", name, got, want)
				}
			}
			// Preflight is answered by CORS before auth and rate limiting.
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on preflight, want empty", ratelimit.LimitHeader, got)
			}
		})
	}
}

func TestCORSActualRequestAllowed(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)
	const origin = "http://localhost:5173"

	t.Run("public route", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{"Origin": origin})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})

	t.Run("protected route", func(t *testing.T) {
		const protectedOrigin = "http://127.0.0.1:5173"
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{
			"Origin":    protectedOrigin,
			"X-API-Key": testAPIKey,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		assertCORSAllowed(t, rec, protectedOrigin)
		assertCORSExposes(t, rec)
	})

	t.Run("request without Origin has no CORS headers", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		assertNoCORSHeaders(t, rec)
	})
}

func TestCORSDisallowedOrigin(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)
	const evil = "https://evil.example"

	t.Run("actual request is processed without CORS headers", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{"Origin": evil})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (request still processed)", rec.Code)
		}
		wantJSONBody(t, rec, `{"status":"ok"}`)
		assertNoCORSHeaders(t, rec)
	})

	t.Run("preflight is not short-circuited", func(t *testing.T) {
		// A disallowed preflight is passed through like any other OPTIONS
		// request; /healthz only supports GET, so the router answers 405 JSON.
		rec := doRequest(env.handler, http.MethodOptions, "/healthz", map[string]string{
			"Origin":                        evil,
			"Access-Control-Request-Method": "GET",
		})
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		assertNoCORSHeaders(t, rec)
	})

	t.Run("protected route ignores disallowed origin", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{
			"Origin":    evil,
			"X-API-Key": testAPIKey,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		wantJSONBody(t, rec, `{"message":"pong"}`)
		assertNoCORSHeaders(t, rec)
	})
}

func TestCORSWildcardOrigin(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute, func(o *Options) {
		o.AllowedOrigins = []string{"*"}
	})
	const origin = "https://any.example"

	t.Run("preflight echoes origin", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodOptions, "/api/v1/ping", map[string]string{
			"Origin":                        origin,
			"Access-Control-Request-Method": "GET",
		})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
		}
		assertCORSAllowed(t, rec, origin)
	})

	t.Run("actual request echoes origin", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{"Origin": origin})
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})
}

func TestNotFound(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)
	const wantBody = `{"error":{"code":"not_found","message":"Resource not found"}}`

	t.Run("unknown path", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/does-not-exist", nil)
		decodeError(t, rec, http.StatusNotFound, "not_found", "Resource not found")
		wantJSONBody(t, rec, wantBody)
		assertNoCORSHeaders(t, rec)
	})

	t.Run("unknown api path with valid key", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/does-not-exist", map[string]string{"X-API-Key": testAPIKey})
		decodeError(t, rec, http.StatusNotFound, "not_found", "Resource not found")
		wantJSONBody(t, rec, wantBody)
	})

	t.Run("unknown api path without key is unauthorized", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/does-not-exist", nil)
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
	})

	t.Run("CORS headers on 404 for allowed origin", func(t *testing.T) {
		const origin = "http://localhost:5173"
		rec := doRequest(env.handler, http.MethodGet, "/does-not-exist", map[string]string{"Origin": origin})
		decodeError(t, rec, http.StatusNotFound, "not_found", "Resource not found")
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})
}

func TestMethodNotAllowed(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)
	const wantBody = `{"error":{"code":"method_not_allowed","message":"Method not allowed"}}`

	t.Run("public route wrong method", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodPost, "/healthz", nil)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		wantJSONBody(t, rec, wantBody)
		assertNoCORSHeaders(t, rec)
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
	})

	t.Run("protected route wrong method with valid key", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodPost, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		wantJSONBody(t, rec, wantBody)
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
	})

	t.Run("protected route wrong method without key is unauthorized", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodPost, "/api/v1/ping", nil)
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		if got := rec.Header().Get("Allow"); got != "" {
			t.Errorf("Allow = %q on 401, want empty", got)
		}
	})

	t.Run("unknown method still advertises allowed methods", func(t *testing.T) {
		rec := doRequest(env.handler, "BREW", "/healthz", nil)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
	})

	t.Run("CORS headers on 405 for allowed origin", func(t *testing.T) {
		const origin = "http://localhost:5173"
		rec := doRequest(env.handler, http.MethodPut, "/healthz", map[string]string{"Origin": origin})
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
	})
}

func TestNewRouterRequiresLimiter(t *testing.T) {
	var panicked bool
	func() {
		defer func() { panicked = recover() != nil }()
		NewRouter(Options{APIKey: testAPIKey})
	}()
	if !panicked {
		t.Fatal("NewRouter without a Limiter did not panic")
	}
}

func TestNewRouterRequiresCache(t *testing.T) {
	var recovered any
	func() {
		defer func() { recovered = recover() }()
		NewRouter(Options{APIKey: testAPIKey, Limiter: ratelimit.New(10, time.Minute)})
	}()
	if recovered == nil {
		t.Fatal("NewRouter without a Cache did not panic")
	}
	if msg, ok := recovered.(string); !ok || !strings.Contains(msg, "Options.Cache is required") {
		t.Errorf("panic = %v, want it to mention Options.Cache is required", recovered)
	}
}

// TestPingAuthHeaderCasing verifies HTTP header-name case-insensitivity: header
// values are read through net/http, which canonicalizes wire header names, so
// clients may send any casing; key values themselves remain case-sensitive.
func TestPingAuthHeaderCasing(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	for _, name := range []string{"x-api-key", "X-Api-Key", "X-API-KEY"} {
		t.Run(name, func(t *testing.T) {
			rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{name: testAPIKey})
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
			}
			wantJSONBody(t, rec, `{"message":"pong"}`)
		})
	}
}

// TestPingDuplicateAPIKeyHeaders verifies duplicate X-API-Key handling at the
// HTTP layer: net/http's Header.Get returns the first value, so later duplicate
// headers are ignored. A wrong first header cannot be rescued by a later valid
// one, and a valid first header is accepted despite a later wrong one.
func TestPingDuplicateAPIKeyHeaders(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	tests := []struct {
		name       string
		values     []string
		wantStatus int
	}{
		{name: "wrong then valid", values: []string{"wrong-key", testAPIKey}, wantStatus: http.StatusUnauthorized},
		{name: "valid then wrong", values: []string{testAPIKey, "wrong-key"}, wantStatus: http.StatusOK},
		{name: "duplicate valid", values: []string{testAPIKey, testAPIKey}, wantStatus: http.StatusOK},
		{name: "empty then valid", values: []string{"", testAPIKey}, wantStatus: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
			req.RemoteAddr = defaultRemoteAddr
			for _, value := range tt.values {
				req.Header.Add("X-API-Key", value)
			}
			rec := httptest.NewRecorder()
			env.handler.ServeHTTP(rec, req)

			if tt.wantStatus == http.StatusOK {
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
				}
				wantJSONBody(t, rec, `{"message":"pong"}`)
				return
			}
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
			}
		})
	}
}

// TestEmptyConfiguredAPIKeyFailsClosed documents the router-level defense in
// depth: an empty configured key rejects every protected request even if a
// caller sends an empty or arbitrary key. Config validation prevents this in
// production; health remains public.
func TestEmptyConfiguredAPIKeyFailsClosed(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute, func(o *Options) { o.APIKey = "" })

	t.Run("ping rejects any key", func(t *testing.T) {
		for _, headers := range []map[string]string{nil, {"X-API-Key": ""}, {"X-API-Key": "anything"}} {
			rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", headers)
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
			}
		}
	})

	t.Run("calculate rejects any key", func(t *testing.T) {
		for _, headers := range []map[string]string{
			{"Content-Type": "application/json"},
			{"Content-Type": "application/json", "X-API-Key": ""},
			{"Content-Type": "application/json", "X-API-Key": "anything"},
		} {
			rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, "1 + 1"), headers)
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		}
	})

	t.Run("health remains public", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		wantJSONBody(t, rec, `{"status":"ok"}`)
	})
}

// TestProtectedMethodHandling pins how standard methods other than a route's
// own method behave under the protected /api/v1 group: auth and rate limiting
// run before method resolution, so a valid key gets a 405 JSON error with the
// correct Allow header and rate-limit headers (and consumes quota), while a
// missing key gets 401 with no quota consumed.
func TestProtectedMethodHandling(t *testing.T) {
	auth := map[string]string{"X-API-Key": testAPIKey}

	t.Run("HEAD without key is unauthorized", func(t *testing.T) {
		env := newTestEnv(t, 10, time.Minute)
		rec := doRequest(env.handler, http.MethodHead, "/api/v1/ping", nil)
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		if got := rec.Header().Get("Allow"); got != "" {
			t.Errorf("Allow = %q on 401, want empty", got)
		}
	})

	t.Run("HEAD with key is 405 with Allow and rate headers", func(t *testing.T) {
		env := newTestEnv(t, 2, time.Minute)
		rec := doRequest(env.handler, http.MethodHead, "/api/v1/ping", auth)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
			t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "2")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}
	})

	t.Run("OPTIONS with key is 405 with Allow POST", func(t *testing.T) {
		env := newTestEnv(t, 2, time.Minute)
		rec := doRequest(env.handler, http.MethodOptions, calculatePath, auth)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "POST" {
			t.Errorf("Allow = %q, want %q", got, "POST")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}
	})

	t.Run("PUT calculate with key is 405 with Allow POST and rate headers", func(t *testing.T) {
		env := newTestEnv(t, 2, time.Minute)
		rec := doRequest(env.handler, http.MethodPut, calculatePath, auth)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "POST" {
			t.Errorf("Allow = %q, want %q", got, "POST")
		}
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
			t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "2")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}
	})

	t.Run("DELETE calculate with key is 405 with Allow POST", func(t *testing.T) {
		env := newTestEnv(t, 2, time.Minute)
		rec := doRequest(env.handler, http.MethodDelete, calculatePath, auth)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "POST" {
			t.Errorf("Allow = %q, want %q", got, "POST")
		}
	})

	t.Run("wrong methods consume the client quota before 405", func(t *testing.T) {
		env := newTestEnv(t, 2, time.Minute)

		rec := doRequest(env.handler, http.MethodGet, calculatePath, auth)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "POST" {
			t.Errorf("GET calculate: Allow = %q, want %q", got, "POST")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("GET calculate: %s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}

		rec = doRequest(env.handler, http.MethodPost, "/api/v1/ping", auth)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("POST ping: Allow = %q, want %q", got, "GET")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("POST ping: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
		}

		// The two 405s spent the whole burst, so an otherwise valid request is
		// now rate limited.
		rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", auth)
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	})
}
