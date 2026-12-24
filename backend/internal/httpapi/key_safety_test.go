package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

// TestUserEnteredAPIKeyVerificationFlow pins the backend contract used by the
// frontend's API-key dialog: a user-entered key is verified with the existing
// protected GET /api/v1/ping (no dedicated verification endpoint), the key is
// accepted only in the X-API-Key header, failed attempts do not consume quota,
// and verification is itself rate limited per client IP.
func TestUserEnteredAPIKeyVerificationFlow(t *testing.T) {
	const (
		configuredKey = "user-entered-verification-key-3a9f"
		wrongKey      = "wrong-user-entered-key-7c2d"
		origin        = "http://localhost:5173"
	)
	env := newTestEnv(t, 2, 2*time.Second, func(o *Options) { o.APIKey = configuredKey })
	auth := map[string]string{"X-API-Key": configuredKey}
	corsAuth := map[string]string{"X-API-Key": configuredKey, "Origin": origin}

	t.Run("health is public and independent of the key", func(t *testing.T) {
		for _, headers := range []map[string]string{nil, {"X-API-Key": wrongKey}, auth} {
			rec := doRequest(env.handler, http.MethodGet, "/healthz", headers)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
			}
			wantJSONBody(t, rec, `{"status":"ok"}`)
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on /healthz, want empty", ratelimit.LimitHeader, got)
			}
			if got := rec.Header().Get("X-API-Key"); got != "" {
				t.Errorf("response includes X-API-Key header %q, want none", got)
			}
		}
	})

	// Missing, wrong, wrong-cased, and query-only keys get the same 401 and
	// consume no quota, so retrying in the dialog cannot exhaust the bucket.
	rejected := []struct {
		name    string
		target  string
		headers map[string]string
	}{
		{name: "missing key", target: "/api/v1/ping"},
		{name: "empty key", target: "/api/v1/ping", headers: map[string]string{"X-API-Key": ""}},
		{name: "wrong key", target: "/api/v1/ping", headers: map[string]string{"X-API-Key": wrongKey}},
		{name: "wrong-case key", target: "/api/v1/ping", headers: map[string]string{"X-API-Key": strings.ToUpper(configuredKey)}},
		{name: "key only in query string", target: "/api/v1/ping?api_key=" + url.QueryEscape(configuredKey)},
	}
	var rejectedBody string
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			rec := doRequest(env.handler, http.MethodGet, tt.target, tt.headers)
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s = %q on 401, want empty (no quota consumed)", ratelimit.LimitHeader, got)
			}
			if rejectedBody == "" {
				rejectedBody = rec.Body.String()
			} else if got := rec.Body.String(); got != rejectedBody {
				t.Errorf("401 body = %q, want identical to missing-key body %q", got, rejectedBody)
			}
		})
	}

	t.Run("valid key verifies via ping and consumes the per-IP quota", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", corsAuth)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		wantJSONBody(t, rec, `{"message":"pong"}`)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "2" {
			t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "2")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)

		rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", auth)
		if rec.Code != http.StatusOK {
			t.Fatalf("second verification: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("second verification: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
		}
	})

	t.Run("further verification attempts are rate limited", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", corsAuth)
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
		// 2 tokens per 2 seconds: one token takes 1 second.
		if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RetryAfterHeader, got, "1")
		}

		// Auth runs before the limiter: a wrong key is still 401, not 429.
		rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": wrongKey})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")

		// Health remains public while the client's bucket is empty.
		rec = doRequest(env.handler, http.MethodGet, "/healthz", nil)
		if rec.Code != http.StatusOK {
			t.Errorf("health while limited: status = %d, want 200", rec.Code)
		}
	})

	t.Run("verification works again after the refill interval", func(t *testing.T) {
		env.clock.Advance(2 * time.Second)
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", auth)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		// A full refill restores capacity 2; this request consumes one token.
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
		}
	})

	t.Run("no dedicated verification endpoint is exposed", func(t *testing.T) {
		// Verification deliberately reuses GET /api/v1/ping; these paths must
		// stay absent so no extra public or protected auth surface is added.
		fresh := newTestEnv(t, 10, time.Minute, func(o *Options) { o.APIKey = configuredKey })
		for _, path := range []string{"/api/v1/verify", "/api/v1/verify-key", "/api/v1/auth"} {
			rec := doRequest(fresh.handler, http.MethodGet, path, auth)
			decodeError(t, rec, http.StatusNotFound, "not_found", "Resource not found")
		}
	})
}

// TestAPIKeyValuesNeverExposedInResponsesHeadersAndLogs sweeps the public and
// protected surface with distinctive configured/presented key values and
// asserts neither value ever appears in a response body, a response header, or
// a log line (nor is the key stored in a response header/cookie). It covers
// success, auth failures, validation/domain errors, 413/415, 404/405, 429,
// recoverer 500s, and CORS preflight.
func TestAPIKeyValuesNeverExposedInResponsesHeadersAndLogs(t *testing.T) {
	const (
		configuredKey = "configured-key-LEAK-CANARY-2f7e9c4b1a6d"
		presentedKey  = "presented-key-LEAK-CANARY-8d3b5a0e6f21"
		origin        = "http://localhost:5173"
	)
	secrets := []string{configuredKey, presentedKey, strings.ToUpper(configuredKey)}

	env := newTestEnv(t, 100, time.Minute, func(o *Options) { o.APIKey = configuredKey })
	auth := map[string]string{"X-API-Key": configuredKey}
	corsAuth := map[string]string{"X-API-Key": configuredKey, "Origin": origin}

	type captured struct {
		name       string
		rec        *httptest.ResponseRecorder
		wantStatus int
	}
	var responses []captured
	add := func(name string, rec *httptest.ResponseRecorder, wantStatus int) {
		responses = append(responses, captured{name: name, rec: rec, wantStatus: wantStatus})
	}

	// Public health endpoint: no key, valid key, wrong key, and a key smuggled
	// through the query string must all produce the same fixed document.
	add("health without key", doRequest(env.handler, http.MethodGet, "/healthz", nil), http.StatusOK)
	add("health with valid key", doRequest(env.handler, http.MethodGet, "/healthz", corsAuth), http.StatusOK)
	add("health with wrong key", doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{
		"X-API-Key": presentedKey,
		"Origin":    origin,
	}), http.StatusOK)
	add("health with key in query", doRequest(env.handler, http.MethodGet, "/healthz?api_key="+url.QueryEscape(configuredKey), nil), http.StatusOK)

	// Verification endpoint: valid, missing, wrong, wrong case, query-only.
	add("ping valid key", doRequest(env.handler, http.MethodGet, "/api/v1/ping", corsAuth), http.StatusOK)
	add("ping missing key", doRequest(env.handler, http.MethodGet, "/api/v1/ping", nil), http.StatusUnauthorized)
	add("ping wrong key", doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": presentedKey}), http.StatusUnauthorized)
	add("ping wrong-case key", doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": strings.ToUpper(configuredKey)}), http.StatusUnauthorized)
	add("ping key in query only", doRequest(env.handler, http.MethodGet, "/api/v1/ping?api_key="+url.QueryEscape(configuredKey), nil), http.StatusUnauthorized)

	// Calculation endpoint: success and every error class, always authenticated.
	add("calculate valid", postCalculate(env, calculateBody(t, "1 + 1"), auth), http.StatusOK)
	add("calculate malformed JSON", postCalculate(env, `{"expression":`, auth), http.StatusBadRequest)
	add("calculate malformed JSON containing presented key", doRequestWithBody(env.handler, http.MethodPost, calculatePath,
		`{"expression":"`+presentedKey, calculateHeaders(auth)), http.StatusBadRequest)
	add("calculate unknown field named like presented key", postCalculate(env,
		`{"expression":"1 + 1","`+presentedKey+`":true}`, auth), http.StatusBadRequest)
	add("calculate missing expression", postCalculate(env, `{}`, auth), http.StatusBadRequest)
	add("calculate invalid syntax", postCalculate(env, calculateBody(t, "2 + * 3"), auth), http.StatusBadRequest)
	add("calculate division by zero", postCalculate(env, calculateBody(t, "1 / 0"), auth), http.StatusBadRequest)
	add("calculate domain error", postCalculate(env, calculateBody(t, "sqrt(-4)"), auth), http.StatusBadRequest)
	add("calculate overflow", postCalculate(env, calculateBody(t, "10 ^ 309"), auth), http.StatusBadRequest)
	add("calculate unsupported media type", doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, "1 + 1"), map[string]string{
		"X-API-Key":    configuredKey,
		"Content-Type": "text/plain",
	}), http.StatusUnsupportedMediaType)
	add("calculate oversized", doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, strings.Repeat("9", maxCalculateBodyBytes)), calculateHeaders(auth)), http.StatusRequestEntityTooLarge)

	// Routing errors and CORS preflight (including the preflight the browser
	// sends for GET /api/v1/ping with X-API-Key).
	add("not found with key", doRequest(env.handler, http.MethodGet, "/does-not-exist", corsAuth), http.StatusNotFound)
	add("method not allowed with key", doRequest(env.handler, http.MethodPost, "/api/v1/ping", auth), http.StatusMethodNotAllowed)
	add("preflight calculate", doRequest(env.handler, http.MethodOptions, calculatePath, map[string]string{
		"Origin":                         origin,
		"Access-Control-Request-Method":  "POST",
		"Access-Control-Request-Headers": "content-type, x-api-key",
	}), http.StatusNoContent)
	add("preflight ping verification", doRequest(env.handler, http.MethodOptions, "/api/v1/ping", map[string]string{
		"Origin":                         origin,
		"Access-Control-Request-Method":  "GET",
		"Access-Control-Request-Headers": "x-api-key",
	}), http.StatusNoContent)

	envResponses := len(responses)

	// 429 from an exhausted bucket (separate env so the main client keeps quota).
	limited := newTestEnv(t, 1, time.Minute, func(o *Options) { o.APIKey = configuredKey })
	if rec := doRequest(limited.handler, http.MethodGet, "/api/v1/ping", auth); rec.Code != http.StatusOK {
		t.Fatalf("priming limited env: status = %d, want 200", rec.Code)
	}
	add("ping rate limited", doRequest(limited.handler, http.MethodGet, "/api/v1/ping", corsAuth), http.StatusTooManyRequests)

	// 500 through the same CORS -> recoverer chain the router uses.
	var panicLogs bytes.Buffer
	panicLogger := slog.New(slog.NewJSONHandler(&panicLogs, nil))
	panicStack := CORS(testOrigins)(Recoverer(panicLogger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom without credentials")
	})))
	add("panic 500", doRequest(panicStack, http.MethodGet, "/api/v1/ping", corsAuth), http.StatusInternalServerError)

	// Response bodies and every response header must be free of both key values.
	for _, response := range responses {
		if response.rec.Code != response.wantStatus {
			t.Errorf("%s: status = %d, want %d; body = %s", response.name, response.rec.Code, response.wantStatus, response.rec.Body.String())
		}
		body := response.rec.Body.String()
		for _, secret := range secrets {
			if strings.Contains(body, secret) {
				t.Errorf("%s: response body exposes an API key value", response.name)
			}
		}
		for name, values := range response.rec.Header() {
			for _, secret := range secrets {
				if strings.Contains(name, secret) {
					t.Errorf("%s: response header name %q exposes an API key value", response.name, name)
				}
			}
			for _, value := range values {
				for _, secret := range secrets {
					if strings.Contains(value, secret) {
						t.Errorf("%s: response header %q exposes an API key value", response.name, name)
					}
				}
			}
		}
		if got := response.rec.Header().Get("X-API-Key"); got != "" {
			t.Errorf("%s: response includes X-API-Key header %q, want none", response.name, got)
		}
		if got := response.rec.Header().Get("Set-Cookie"); got != "" {
			t.Errorf("%s: response sets a cookie %q, want stateless key handling", response.name, got)
		}
	}

	// Health responses reveal nothing beyond the fixed status document and no
	// auth/rate-limit metadata (regardless of any credential sent with them).
	for _, response := range responses {
		if !strings.HasPrefix(response.name, "health ") {
			continue
		}
		wantJSONBody(t, response.rec, `{"status":"ok"}`)
		if got := response.rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s: %s = %q, want empty", response.name, ratelimit.LimitHeader, got)
		}
		if got := response.rec.Header().Get(ratelimit.RemainingHeader); got != "" {
			t.Errorf("%s: %s = %q, want empty", response.name, ratelimit.RemainingHeader, got)
		}
	}

	// Logs never contain key values, key/query material, or the credential
	// header name. The log assertions are meaningful only if requests were
	// actually logged, so check the entry counts too.
	for group, logs := range map[string]string{
		"router logs":  env.logs.String(),
		"limited logs": limited.logs.String(),
		"panic logs":   panicLogs.String(),
	} {
		for _, secret := range secrets {
			if strings.Contains(logs, secret) {
				t.Errorf("%s expose an API key value", group)
			}
		}
		for _, forbidden := range []string{"X-API-Key", "x-api-key", "api_key"} {
			if strings.Contains(logs, forbidden) {
				t.Errorf("%s contain %q (header/query material must not be logged): %s", group, forbidden, logs)
			}
		}
	}
	if entries := decodeLogEntries(t, env.logs.Bytes()); len(entries) != envResponses {
		t.Errorf("router log entries = %d, want %d (one per request)", len(entries), envResponses)
	}
	if entries := decodeLogEntries(t, limited.logs.Bytes()); len(entries) != 2 {
		t.Errorf("limited log entries = %d, want 2", len(entries))
	}
	if entries := decodeLogEntries(t, panicLogs.Bytes()); len(entries) != 1 || entries[0]["msg"] != "panic recovered" {
		t.Errorf("panic logs = %v, want one panic recovered entry", entries)
	}
}
