package ratelimit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// serve sends one GET request through h with the given remote address and
// headers.
func serve(h http.Handler, remoteAddr string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	req.RemoteAddr = remoteAddr
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// okNext returns a handler that counts calls and responds 200 "ok".
func okNext(calls *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

// assertErrorEnvelope checks the status and standard JSON error envelope.
func assertErrorEnvelope(t *testing.T, rec *httptest.ResponseRecorder, status int, code, message string) {
	t.Helper()

	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, status, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
		t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
	}
	var env httpjson.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v; body = %s", err, rec.Body.String())
	}
	if env.Error.Code != code || env.Error.Message != message {
		t.Errorf("error = %+v, want code %q message %q", env.Error, code, message)
	}
}

func TestMiddlewareAllowAndDeny(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 3, 3*time.Second) // 1 token per second

	calls := 0
	keyFunc := func(r *http.Request) string { return r.Header.Get("X-Test-Key") }
	h := l.Middleware(keyFunc)(okNext(&calls))

	// The first three requests consume the burst and report remaining tokens.
	for i, wantRemaining := range []string{"2", "1", "0"} {
		rec := serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "alpha"})
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200; body = %s", i+1, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get(LimitHeader); got != "3" {
			t.Errorf("request %d: %s = %q, want %q", i+1, LimitHeader, got, "3")
		}
		if got := rec.Header().Get(RemainingHeader); got != wantRemaining {
			t.Errorf("request %d: %s = %q, want %q", i+1, RemainingHeader, got, wantRemaining)
		}
		if got := rec.Header().Get(RetryAfterHeader); got != "" {
			t.Errorf("request %d: %s = %q, want empty on allow", i+1, RetryAfterHeader, got)
		}
	}
	if calls != 3 {
		t.Fatalf("next calls = %d, want 3", calls)
	}

	// The fourth request is denied; the handler must not run.
	rec := serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "alpha"})
	assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
	wantBody := `{"error":{"code":"rate_limit_exceeded","message":"Rate limit exceeded. Try again later."}}`
	if got := rec.Body.String(); got != wantBody {
		t.Errorf("429 body = %q, want %q", got, wantBody)
	}
	if got := rec.Header().Get(LimitHeader); got != "3" {
		t.Errorf("%s = %q on 429, want %q", LimitHeader, got, "3")
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("%s = %q on 429, want %q", RemainingHeader, got, "0")
	}
	// 3 tokens per 3 seconds means one token after one second.
	if got := rec.Header().Get(RetryAfterHeader); got != "1" {
		t.Errorf("%s = %q on 429, want %q", RetryAfterHeader, got, "1")
	}
	if calls != 3 {
		t.Fatalf("next calls = %d after denial, want 3", calls)
	}

	// After one second a single token has refilled and is consumed.
	clock.Advance(time.Second)
	rec = serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "alpha"})
	if rec.Code != http.StatusOK {
		t.Fatalf("after refill: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("after refill: %s = %q, want %q", RemainingHeader, got, "0")
	}
	if calls != 4 {
		t.Fatalf("next calls = %d, want 4", calls)
	}

	// A different key has an independent full bucket.
	rec = serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "beta"})
	if rec.Code != http.StatusOK {
		t.Fatalf("beta: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(LimitHeader); got != "3" {
		t.Errorf("beta: %s = %q, want %q", LimitHeader, got, "3")
	}
	if got := rec.Header().Get(RemainingHeader); got != "2" {
		t.Errorf("beta: %s = %q, want %q", RemainingHeader, got, "2")
	}
	if calls != 5 {
		t.Fatalf("next calls = %d, want 5", calls)
	}
}

// TestMiddlewareDefaultsToClientIP checks that Middleware(nil) and explicit
// Middleware(ClientIP) key buckets by the direct client address: same IP shares
// a bucket across source ports, different IPs are independent, IPv6 is its own
// bucket, and forwarding headers cannot spoof the key.
func TestMiddlewareDefaultsToClientIP(t *testing.T) {
	tests := []struct {
		name    string
		keyFunc KeyFunc
	}{
		{name: "nil key func defaults to ClientIP", keyFunc: nil},
		{name: "explicit ClientIP", keyFunc: ClientIP},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			l := newTestLimiter(clock, 2, time.Second)

			calls := 0
			h := l.Middleware(tt.keyFunc)(okNext(&calls))

			// Same IP from different source ports shares one bucket.
			rec := serve(h, "198.51.100.7:40001", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("client 1 first request: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get(LimitHeader); got != "2" {
				t.Errorf("client 1 first request: %s = %q, want %q", LimitHeader, got, "2")
			}
			if got := rec.Header().Get(RemainingHeader); got != "1" {
				t.Errorf("client 1 first request: %s = %q, want %q", RemainingHeader, got, "1")
			}

			rec = serve(h, "198.51.100.7:40002", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("client 1 second request: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get(RemainingHeader); got != "0" {
				t.Errorf("client 1 second request: %s = %q, want %q", RemainingHeader, got, "0")
			}

			rec = serve(h, "198.51.100.7:40003", nil)
			assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
			if got := rec.Header().Get(RetryAfterHeader); got != "1" {
				t.Errorf("client 1 third request: %s = %q, want %q", RetryAfterHeader, got, "1")
			}

			// A different IPv4 address gets its own bucket.
			rec = serve(h, "198.51.100.8:40001", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("client 2: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get(RemainingHeader); got != "1" {
				t.Errorf("client 2: %s = %q, want %q", RemainingHeader, got, "1")
			}

			// Forwarding headers are client-controlled and ignored: the request
			// is still charged to 198.51.100.7, whose bucket is empty.
			rec = serve(h, "198.51.100.7:40004", map[string]string{
				"X-Forwarded-For": "198.51.100.8",
				"X-Real-IP":       "198.51.100.8",
				"Forwarded":       "for=198.51.100.8",
			})
			assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)

			// IPv6 clients are keyed by their own address.
			rec = serve(h, "[2001:db8::1]:5555", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("IPv6 client: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get(RemainingHeader); got != "1" {
				t.Errorf("IPv6 client: %s = %q, want %q", RemainingHeader, got, "1")
			}

			// Requests without a remote address share the "unknown" bucket.
			rec = serve(h, "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("unknown client first request: status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get(RemainingHeader); got != "1" {
				t.Errorf("unknown client first request: %s = %q, want %q", RemainingHeader, got, "1")
			}
			rec = serve(h, "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("unknown client second request: status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get(RemainingHeader); got != "0" {
				t.Errorf("unknown client second request: %s = %q, want %q", RemainingHeader, got, "0")
			}
			rec = serve(h, "", nil)
			assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)

			// Allowed requests: 2 for client 1, 1 for client 2, 1 for IPv6,
			// 2 for the unknown client.
			if calls != 6 {
				t.Errorf("next calls = %d, want 6", calls)
			}
		})
	}
}

func TestMiddlewareCustomKeyFuncAndFallback(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 1, time.Second)

	calls := 0
	keyFunc := func(r *http.Request) string { return r.Header.Get("X-Test-Key") }
	h := l.Middleware(keyFunc)(okNext(&calls))

	// A custom key gets its own bucket.
	rec := serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "alpha"})
	if rec.Code != http.StatusOK {
		t.Fatalf("alpha: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("alpha: %s = %q, want %q", RemainingHeader, got, "0")
	}

	// An empty custom key uses the shared fallback bucket, regardless of the
	// request's remote address.
	rec = serve(h, "192.0.2.1:1234", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("fallback first request: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(LimitHeader); got != "1" {
		t.Errorf("fallback first request: %s = %q, want %q", LimitHeader, got, "1")
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("fallback first request: %s = %q, want %q", RemainingHeader, got, "0")
	}
	rec = serve(h, "192.0.2.2:9999", map[string]string{"X-Test-Key": ""})
	assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
	if got := rec.Header().Get(RetryAfterHeader); got != "1" {
		t.Errorf("fallback second request: %s = %q, want %q", RetryAfterHeader, got, "1")
	}

	// Another custom key is independent of both alpha and the fallback bucket.
	rec = serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "beta"})
	if rec.Code != http.StatusOK {
		t.Fatalf("beta: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}

	// alpha is still empty.
	rec = serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "alpha"})
	assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)

	// After the refill interval, alpha is allowed again.
	clock.Advance(time.Second)
	rec = serve(h, "192.0.2.1:1234", map[string]string{"X-Test-Key": "alpha"})
	if rec.Code != http.StatusOK {
		t.Fatalf("alpha after refill: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("alpha after refill: %s = %q, want %q", RemainingHeader, got, "0")
	}

	// Allowed requests: alpha, fallback, beta, alpha after refill.
	if calls != 4 {
		t.Errorf("next calls = %d, want 4", calls)
	}
}

func TestMiddlewareRetryAfterRounding(t *testing.T) {
	tests := []struct {
		name           string
		limit          int
		interval       time.Duration
		wantRetryAfter string
	}{
		{name: "one per minute", limit: 1, interval: time.Minute, wantRetryAfter: "60"},
		{name: "two per five seconds", limit: 2, interval: 5 * time.Second, wantRetryAfter: "3"},
		{name: "three per two seconds", limit: 3, interval: 2 * time.Second, wantRetryAfter: "1"},
		{name: "thirty per minute", limit: 30, interval: time.Minute, wantRetryAfter: "2"},
		{name: "sixty per minute", limit: 60, interval: time.Minute, wantRetryAfter: "1"},
		{name: "sixty per ten seconds", limit: 60, interval: 10 * time.Second, wantRetryAfter: "1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			l := newTestLimiter(clock, tt.limit, tt.interval)

			calls := 0
			h := l.Middleware(func(*http.Request) string { return "client" })(okNext(&calls))

			for i := 0; i < tt.limit; i++ {
				rec := serve(h, "192.0.2.1:1234", nil)
				if rec.Code != http.StatusOK {
					t.Fatalf("request %d: status = %d, want 200; body = %s", i+1, rec.Code, rec.Body.String())
				}
			}

			rec := serve(h, "192.0.2.1:1234", nil)
			assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
			if got := rec.Header().Get(LimitHeader); got != strconv.Itoa(tt.limit) {
				t.Errorf("%s = %q on 429, want %q", LimitHeader, got, strconv.Itoa(tt.limit))
			}
			if got := rec.Header().Get(RemainingHeader); got != "0" {
				t.Errorf("%s = %q on 429, want %q", RemainingHeader, got, "0")
			}
			if got := rec.Header().Get(RetryAfterHeader); got != tt.wantRetryAfter {
				t.Errorf("%s = %q on 429, want %q", RetryAfterHeader, got, tt.wantRetryAfter)
			}
			if calls != tt.limit {
				t.Errorf("next calls = %d, want %d", calls, tt.limit)
			}
		})
	}
}

func TestMiddlewareRetryAfterRoundsUpOverTime(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 1, 4*time.Second) // one token every 4 seconds

	calls := 0
	h := l.Middleware(func(*http.Request) string { return "client" })(okNext(&calls))

	// Drain the single token.
	if rec := serve(h, "192.0.2.1:1234", nil); rec.Code != http.StatusOK {
		t.Fatalf("initial request: status = %d, want 200", rec.Code)
	}

	steps := []struct {
		name           string
		advance        time.Duration
		wantStatus     int
		wantRetryAfter string
	}{
		{name: "empty bucket waits 4s", advance: 0, wantStatus: http.StatusTooManyRequests, wantRetryAfter: "4"},
		{name: "one second elapsed waits 3s", advance: time.Second, wantStatus: http.StatusTooManyRequests, wantRetryAfter: "3"},
		{name: "two seconds elapsed waits 2s", advance: time.Second, wantStatus: http.StatusTooManyRequests, wantRetryAfter: "2"},
		{name: "four seconds elapsed allows the request", advance: 2 * time.Second, wantStatus: http.StatusOK},
	}

	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			if step.advance > 0 {
				clock.Advance(step.advance)
			}
			rec := serve(h, "192.0.2.1:1234", nil)
			if rec.Code != step.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, step.wantStatus, rec.Body.String())
			}
			if step.wantStatus == http.StatusTooManyRequests {
				assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
				if got := rec.Header().Get(RetryAfterHeader); got != step.wantRetryAfter {
					t.Errorf("%s = %q, want %q", RetryAfterHeader, got, step.wantRetryAfter)
				}
				return
			}
			if got := rec.Header().Get(RetryAfterHeader); got != "" {
				t.Errorf("%s = %q on allow, want empty", RetryAfterHeader, got)
			}
		})
	}

	if calls != 2 {
		t.Fatalf("next calls = %d, want 2 (initial allow plus refilled allow)", calls)
	}
}

func TestClientIP(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		want       string
	}{
		{name: "IPv4 with port", remoteAddr: "192.0.2.10:54321", want: "192.0.2.10"},
		{name: "IPv4 loopback with port", remoteAddr: "127.0.0.1:12345", want: "127.0.0.1"},
		{name: "IPv6 with port", remoteAddr: "[2001:db8::1]:443", want: "2001:db8::1"},
		{name: "IPv6 loopback with port", remoteAddr: "[::1]:54321", want: "::1"},
		{name: "bare IPv4", remoteAddr: "192.0.2.10", want: "192.0.2.10"},
		{name: "bare IPv6", remoteAddr: "2001:db8::1", want: "2001:db8::1"},
		{name: "empty remote address", remoteAddr: "", want: "unknown"},
		{name: "whitespace remote address", remoteAddr: "   ", want: "unknown"},
		{name: "trimmed address", remoteAddr: " 192.0.2.10:80 ", want: "192.0.2.10"},
		{name: "malformed address", remoteAddr: "not-an-address", want: "not-an-address"},
		{name: "extra colon", remoteAddr: "host:port:extra", want: "host:port:extra"},
		{name: "empty host with port falls back to address", remoteAddr: ":1234", want: ":1234"},
		{name: "bracketed IPv6 without port falls back to address", remoteAddr: "[2001:db8::1]", want: "[2001:db8::1]"},
		{
			name:       "ignores X-Forwarded-For",
			remoteAddr: "192.0.2.10:1234",
			headers:    map[string]string{"X-Forwarded-For": "203.0.113.9"},
			want:       "192.0.2.10",
		},
		{
			name:       "ignores all forwarding headers",
			remoteAddr: "192.0.2.10:1234",
			headers: map[string]string{
				"X-Forwarded-For": "203.0.113.9, 198.51.100.7",
				"X-Real-IP":       "203.0.113.9",
				"Forwarded":       "for=203.0.113.9",
			},
			want: "192.0.2.10",
		},
		{
			name:       "forwarding headers cannot supply an address",
			remoteAddr: "",
			headers:    map[string]string{"X-Forwarded-For": "203.0.113.9"},
			want:       "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			for name, value := range tt.headers {
				req.Header.Set(name, value)
			}
			if got := ClientIP(req); got != tt.want {
				t.Errorf("ClientIP(RemoteAddr=%q) = %q, want %q", tt.remoteAddr, got, tt.want)
			}
		})
	}

	t.Run("nil request", func(t *testing.T) {
		if got := ClientIP(nil); got != "unknown" {
			t.Errorf("ClientIP(nil) = %q, want %q", got, "unknown")
		}
	})
}
