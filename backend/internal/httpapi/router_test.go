package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/auth"
	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

func TestHealthz(t *testing.T) {
	env := newTestEnv(t, 1, 2)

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
	env := newTestEnv(t, 1, 2)

	invalid := []struct {
		name    string
		headers map[string]string
	}{
		{name: "missing key", headers: nil},
		{name: "empty key", headers: map[string]string{"X-API-Key": ""}},
		{name: "wrong key", headers: map[string]string{"X-API-Key": "wrong-key"}},
		{name: "key prefix", headers: map[string]string{"X-API-Key": "test-api"}},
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
	// Burst of 2, refilling one token every 2 seconds.
	env := newTestEnv(t, 0.5, 2)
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
	env := newTestEnv(t, 1, 2)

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
	env := newTestEnv(t, 1, 2)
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
	env := newTestEnv(t, 1, 2)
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
	env := newTestEnv(t, 1, 2, func(o *Options) {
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
	env := newTestEnv(t, 1, 2)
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
	env := newTestEnv(t, 1, 2)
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

func TestRateLimitKeyUsesAuthContext(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	if got := rateLimitKey(req); got != "" {
		t.Errorf("rateLimitKey(no auth context) = %q, want empty fallback", got)
	}

	req = req.WithContext(auth.WithAPIKey(req.Context(), "key-123"))
	if got := rateLimitKey(req); got != "key-123" {
		t.Errorf("rateLimitKey(auth context) = %q, want %q", got, "key-123")
	}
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
