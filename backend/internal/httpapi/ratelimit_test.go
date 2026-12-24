package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

// postCalculateFrom sends an authenticated calculate request from remoteAddr.
func postCalculateFrom(t *testing.T, env *testEnv, remoteAddr, expression string, overrides map[string]string) *httptest.ResponseRecorder {
	return doRequestWithBodyFrom(env.handler, http.MethodPost, calculatePath, remoteAddr, calculateBody(t, expression), calculateHeaders(overrides))
}

// TestAllCalculatorEndpointsRequireAPIKey verifies that every protected
// calculator endpoint rejects missing and invalid keys with 401 (without
// consuming rate-limit quota) and accepts the configured key.
func TestAllCalculatorEndpointsRequireAPIKey(t *testing.T) {
	env := newTestEnv(t, 100, time.Minute)
	const remote = "198.51.100.4:4000"

	endpoints := []struct {
		name   string
		method string
		path   string
		body   string
		check  func(t *testing.T, rec *httptest.ResponseRecorder)
	}{
		{
			name:   "ping",
			method: http.MethodGet,
			path:   "/api/v1/ping",
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				t.Helper()
				wantJSONBody(t, rec, `{"message":"pong"}`)
			},
		},
		{
			name:   "calculate",
			method: http.MethodPost,
			path:   calculatePath,
			body:   calculateBody(t, "1 + 1"),
			check: func(t *testing.T, rec *httptest.ResponseRecorder) {
				t.Helper()
				got := decodeCalculateSuccess(t, rec)
				if got.Result != 2 {
					t.Errorf("result = %v, want 2", got.Result)
				}
			},
		},
	}

	for _, ep := range endpoints {
		t.Run(ep.name, func(t *testing.T) {
			baseHeaders := map[string]string{"X-API-Key": testAPIKey}
			if ep.method == http.MethodPost {
				baseHeaders["Content-Type"] = "application/json"
			}

			t.Run("missing key is 401", func(t *testing.T) {
				headers := map[string]string{}
				if ep.method == http.MethodPost {
					headers["Content-Type"] = "application/json"
				}
				rec := doRequestWithBodyFrom(env.handler, ep.method, ep.path, remote, ep.body, headers)
				decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
				if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
					t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
				}
			})

			t.Run("invalid key is 401", func(t *testing.T) {
				headers := map[string]string{"X-API-Key": "wrong-key"}
				if ep.method == http.MethodPost {
					headers["Content-Type"] = "application/json"
				}
				rec := doRequestWithBodyFrom(env.handler, ep.method, ep.path, remote, ep.body, headers)
				decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
				if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
					t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
				}
			})

			t.Run("valid key succeeds", func(t *testing.T) {
				rec := doRequestWithBodyFrom(env.handler, ep.method, ep.path, remote, ep.body, baseHeaders)
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
				}
				ep.check(t, rec)
				if got := rec.Header().Get(ratelimit.LimitHeader); got != "100" {
					t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "100")
				}
			})
		})
	}
}

// TestDefaultRateLimitSixtyPerMinutePerClientIP exercises the product default
// (60 requests per minute per client IP): a burst of 60 is allowed, the 61st is
// rejected with Retry-After, one token refills after a second, both API routes
// share the IP's bucket, a second IP is unaffected, and /healthz is exempt.
func TestDefaultRateLimitSixtyPerMinutePerClientIP(t *testing.T) {
	env := newTestEnv(t, 60, time.Minute)
	const (
		clientA = "198.51.100.10:5000"
		clientB = "198.51.100.20:5001"
		origin  = "http://localhost:5173"
	)
	headers := map[string]string{"X-API-Key": testAPIKey}

	for i := 1; i <= 60; i++ {
		rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, headers)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200; body = %s", i, rec.Code, rec.Body.String())
		}
		if got, want := rec.Header().Get(ratelimit.LimitHeader), "60"; got != want {
			t.Fatalf("request %d: %s = %q, want %q", i, ratelimit.LimitHeader, got, want)
		}
		if got, want := rec.Header().Get(ratelimit.RemainingHeader), strconv.Itoa(60-i); got != want {
			t.Fatalf("request %d: %s = %q, want %q", i, ratelimit.RemainingHeader, got, want)
		}
	}

	// The 61st request from client A is denied with the full 429 contract.
	rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, map[string]string{
		"X-API-Key": testAPIKey,
		"Origin":    origin,
	})
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	if got := rec.Header().Get(ratelimit.LimitHeader); got != "60" {
		t.Errorf("429: %s = %q, want %q", ratelimit.LimitHeader, got, "60")
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("429: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}
	if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "1" {
		t.Errorf("429: %s = %q, want %q (one token/sec refill)", ratelimit.RetryAfterHeader, got, "1")
	}
	assertCORSAllowed(t, rec, origin)
	assertCORSExposes(t, rec)

	// The calculate route shares client A's exhausted bucket.
	rec = postCalculateFrom(t, env, clientA, "1 + 1", nil)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")

	// /healthz stays public and exempt while client A's bucket is empty.
	rec = doRequestFrom(env.handler, http.MethodGet, "/healthz", clientA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health: status = %d, want 200", rec.Code)
	}
	wantJSONBody(t, rec, `{"status":"ok"}`)
	if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
		t.Errorf("health: %s = %q, want empty", ratelimit.LimitHeader, got)
	}

	// CORS preflight is answered before rate limiting even while exhausted.
	rec = doRequestFrom(env.handler, http.MethodOptions, calculatePath, clientA, map[string]string{
		"Origin":                         origin,
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "content-type, x-api-key",
	})
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight while exhausted: status = %d, want 204; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
		t.Errorf("preflight while exhausted: %s = %q, want empty", ratelimit.LimitHeader, got)
	}
	assertCORSAllowed(t, rec, origin)

	// Client B has its own full bucket and can use both routes. Forwarding
	// headers claiming to be client A are ignored: the key is B's direct IP.
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientB, map[string]string{
		"X-API-Key":       testAPIKey,
		"X-Forwarded-For": "198.51.100.10",
		"X-Real-IP":       "198.51.100.10",
		"Forwarded":       "for=198.51.100.10",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("client B ping: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "59" {
		t.Errorf("client B: %s = %q, want %q", ratelimit.RemainingHeader, got, "59")
	}
	rec = postCalculateFrom(t, env, clientB, "2 + 2", nil)
	got := decodeCalculateSuccess(t, rec)
	if got.Result != 4 {
		t.Errorf("client B calculate: result = %v, want 4", got.Result)
	}

	// Client A regains exactly one token after one second (1 token/sec), then
	// is limited again immediately.
	env.clock.Advance(time.Second)
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("after 1s: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("after 1s: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, headers)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
}

// TestRateLimitPerClientIP verifies client isolation by direct client IP:
// different IPs get independent buckets, the port does not matter, IPv6 is
// handled, and both API routes share each client's bucket.
func TestRateLimitPerClientIP(t *testing.T) {
	env := newTestEnv(t, 2, 2*time.Second)
	const (
		clientA     = "203.0.113.10:4000"
		clientASame = "203.0.113.10:9999" // same IP, different source port
		clientB     = "203.0.113.20:4001"
		clientIPv6  = "[2001:db8::1]:443"
		origin      = "http://localhost:5173"
		pingAuth    = "X-API-Key"
	)
	auth := map[string]string{pingAuth: testAPIKey}

	// Client A consumes its full burst.
	for i := 0; i < 2; i++ {
		rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, auth)
		if rec.Code != http.StatusOK {
			t.Fatalf("client A request %d: status = %d, want 200", i+1, rec.Code)
		}
	}

	// Third request from A is limited, with full headers and CORS exposure.
	// Spoofed forwarding headers must not move the request to another bucket.
	rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, map[string]string{
		"X-API-Key":       testAPIKey,
		"Origin":          origin,
		"X-Forwarded-For": "203.0.113.99",
		"X-Real-IP":       "203.0.113.99",
		"Forwarded":       "for=203.0.113.99",
	})
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "1" {
		t.Errorf("client A 429: %s = %q, want %q", ratelimit.RetryAfterHeader, got, "1")
	}
	if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
		t.Errorf("client A 429: %s = %q, want %q", ratelimit.LimitHeader, got, "2")
	}
	assertCORSAllowed(t, rec, origin)
	assertCORSExposes(t, rec)

	// Calculate from A shares A's exhausted bucket; same IP on a different port
	// resolves to the same client entry.
	rec = postCalculateFrom(t, env, clientA, "1 + 1", nil)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientASame, auth)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")

	// Client A can still use the public health endpoint.
	rec = doRequestFrom(env.handler, http.MethodGet, "/healthz", clientA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health from limited client: status = %d, want 200", rec.Code)
	}

	// Client B has an independent bucket shared across ping and calculate.
	rec = postCalculateFrom(t, env, clientB, "2 + 2", nil)
	got := decodeCalculateSuccess(t, rec)
	if got.Result != 4 {
		t.Errorf("client B calculate: result = %v, want 4", got.Result)
	}
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientB, auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("client B ping: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	rec = postCalculateFrom(t, env, clientB, "3 + 3", nil)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")

	// IPv6 clients are keyed by their address too.
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientIPv6, auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("IPv6 client: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
		t.Errorf("IPv6 client: %s = %q, want %q", ratelimit.RemainingHeader, got, "1")
	}

	// After one full interval (2s), an idle client bucket is refilled to full
	// capacity (or replaced by cleanup), and the same IP (any port) shares it.
	env.clock.Advance(2 * time.Second)
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("after interval, client A: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
		t.Errorf("after interval, client A: %s = %q, want %q (full bucket)", ratelimit.RemainingHeader, got, "1")
	}
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientASame, auth)
	if rec.Code != http.StatusOK {
		t.Fatalf("after interval, client A same IP diff port: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("after interval, client A same IP diff port: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientASame, auth)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
}

// TestAuthRunsBeforeRateLimit verifies the ordering: authentication failures
// return 401 without consuming or being blocked by the client's rate-limit
// bucket, while valid-key requests consume it.
func TestAuthRunsBeforeRateLimit(t *testing.T) {
	env := newTestEnv(t, 1, time.Minute)
	const remote = "198.51.100.7:5000"

	// Several invalid / missing key requests must not touch the single token.
	for i := 0; i < 3; i++ {
		rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", remote, map[string]string{"X-API-Key": "wrong-key"})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("invalid key %d: %s = %q on 401, want empty", i+1, ratelimit.LimitHeader, got)
		}
	}
	rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", remote, nil)
	decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")

	// Valid key consumes the only token.
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", remote, map[string]string{"X-API-Key": testAPIKey})
	if rec.Code != http.StatusOK {
		t.Fatalf("valid ping: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}

	// With the bucket empty, invalid keys still get 401 (not 429) on both
	// routes, while valid keys get 429.
	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", remote, map[string]string{"X-API-Key": "wrong-key"})
	decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
	rec = doRequestWithBodyFrom(env.handler, http.MethodPost, calculatePath, remote, calculateBody(t, "1 + 1"), map[string]string{
		"Content-Type": "application/json",
		"X-API-Key":    "wrong-key",
	})
	decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")

	rec = doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", remote, map[string]string{"X-API-Key": testAPIKey})
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	rec = postCalculateFrom(t, env, remote, "1 + 1", nil)
	decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
}

// TestRateLimitExemptions proves that /healthz and CORS preflight requests are
// not merely missing rate-limit headers: they never touch the token bucket, so
// a client with a single-token quota can still make a full protected request
// afterwards.
func TestRateLimitExemptions(t *testing.T) {
	t.Run("health does not consume quota", func(t *testing.T) {
		env := newTestEnv(t, 1, time.Minute)
		for i := 0; i < 5; i++ {
			rec := doRequest(env.handler, http.MethodGet, "/healthz", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("health request %d: status = %d, want 200", i+1, rec.Code)
			}
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("health request %d: %s = %q, want empty", i+1, ratelimit.LimitHeader, got)
			}
		}

		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
		if rec.Code != http.StatusOK {
			t.Fatalf("ping after health calls: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("ping after health calls: %s = %q, want %q (token was intact)", ratelimit.RemainingHeader, got, "0")
		}
	})

	t.Run("preflight does not consume quota", func(t *testing.T) {
		env := newTestEnv(t, 1, time.Minute)
		rec := doRequest(env.handler, http.MethodOptions, calculatePath, map[string]string{
			"Origin":                        "http://localhost:5173",
			"Access-Control-Request-Method": "POST",
		})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("preflight status = %d, want 204", rec.Code)
		}

		rec = postCalculate(env, calculateBody(t, "1 + 1"), nil)
		got := decodeCalculateSuccess(t, rec)
		if got.Result != 2 {
			t.Errorf("result = %v, want 2", got.Result)
		}
		if h := rec.Header().Get(ratelimit.RemainingHeader); h != "0" {
			t.Errorf("calculate after preflight: %s = %q, want %q (token was intact)", ratelimit.RemainingHeader, h, "0")
		}
	})
}

// TestConcurrentRequestsRespectPerIPLimit drives the full router from many
// goroutines at once. With a static fake clock, each client IP must get exactly
// its configured burst (shared across ping and calculate) and no more; the
// other client IP must remain unaffected. It also exercises concurrent request
// logging and verifies the API key never appears in the logs.
func TestConcurrentRequestsRespectPerIPLimit(t *testing.T) {
	const (
		limit    = 5
		perIP    = 24
		clientA  = "203.0.113.60:4000"
		clientB  = "203.0.113.61:4000"
		calcBody = `{"expression":"1 + 1"}`
	)

	env := newTestEnv(t, limit, time.Minute)

	type result struct {
		client string
		status int
	}
	results := make(chan result, 2*perIP)
	var wg sync.WaitGroup

	// Client A mixes ping and calculate; both routes share its bucket.
	for i := 0; i < perIP; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			headers := map[string]string{"X-API-Key": testAPIKey, "Content-Type": "application/json"}
			if i%2 == 0 {
				rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientA, headers)
				results <- result{client: "A", status: rec.Code}
				return
			}
			rec := doRequestWithBodyFrom(env.handler, http.MethodPost, calculatePath, clientA, calcBody, headers)
			results <- result{client: "A", status: rec.Code}
		}(i)
	}

	// Client B only calls ping, from a different IP.
	for i := 0; i < perIP; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := doRequestFrom(env.handler, http.MethodGet, "/api/v1/ping", clientB, map[string]string{"X-API-Key": testAPIKey})
			results <- result{client: "B", status: rec.Code}
		}()
	}

	wg.Wait()
	close(results)

	counts := map[string]map[int]int{"A": {}, "B": {}}
	for r := range results {
		counts[r.client][r.status]++
	}
	for _, client := range []string{"A", "B"} {
		got := counts[client]
		if got[http.StatusOK] != limit {
			t.Errorf("client %s: 200 count = %d, want %d", client, got[http.StatusOK], limit)
		}
		if got[http.StatusTooManyRequests] != perIP-limit {
			t.Errorf("client %s: 429 count = %d, want %d", client, got[http.StatusTooManyRequests], perIP-limit)
		}
		if len(got) != 2 {
			t.Errorf("client %s: unexpected status counts %v, want only 200 and 429", client, got)
		}
	}

	// Every request produced exactly one structured log line, the JSON body of
	// the calculate requests was never logged, and the API key never appears.
	logs := env.logs.String()
	if strings.Contains(logs, testAPIKey) {
		t.Errorf("concurrent request logs contain the API key")
	}
	if strings.Contains(logs, "1 + 1") {
		t.Errorf("concurrent request logs contain the request body")
	}
	if entries := decodeLogEntries(t, env.logs.Bytes()); len(entries) != 2*perIP {
		t.Errorf("log entry count = %d, want %d", len(entries), 2*perIP)
	}
}

// TestRateLimitPrecedesRoutingErrors pins the documented ordering inside the
// protected /api/v1 group for standard HTTP methods with an exhausted bucket:
// a valid-key client gets 429 before route resolution (so no 404/405 and no
// Allow header), while an unauthenticated client still gets 401 before any of
// routing or rate limiting.
func TestRateLimitPrecedesRoutingErrors(t *testing.T) {
	env := newTestEnv(t, 1, time.Minute)
	auth := map[string]string{"X-API-Key": testAPIKey}

	// Spend the single token.
	if rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", auth); rec.Code != http.StatusOK {
		t.Fatalf("priming request: status = %d, want 200", rec.Code)
	}

	requests := []struct {
		name   string
		method string
		path   string
	}{
		{name: "unknown path", method: http.MethodGet, path: "/api/v1/does-not-exist"},
		{name: "wrong method on ping", method: http.MethodPost, path: "/api/v1/ping"},
		{name: "wrong method on calculate", method: http.MethodGet, path: calculatePath},
		{name: "wrong method PUT on calculate", method: http.MethodPut, path: calculatePath},
	}

	for _, tt := range requests {
		t.Run("valid key exhausted: "+tt.name, func(t *testing.T) {
			rec := doRequest(env.handler, tt.method, tt.path, auth)
			decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
			// Rate limiting short-circuits before routing, so no Allow header.
			if got := rec.Header().Get("Allow"); got != "" {
				t.Errorf("Allow = %q on 429, want empty (routing not reached)", got)
			}
		})

		t.Run("missing key: "+tt.name, func(t *testing.T) {
			rec := doRequest(env.handler, tt.method, tt.path, nil)
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
			}
			if got := rec.Header().Get("Allow"); got != "" {
				t.Errorf("Allow = %q on 401, want empty", got)
			}
		})
	}
}
