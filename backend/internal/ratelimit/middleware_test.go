package ratelimit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// serve sends one GET request through h, optionally setting the bucket key
// header used by the test KeyFuncs.
func serve(h http.Handler, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
	if key != "" {
		req.Header.Set("X-Test-Key", key)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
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
	l := newTestLimiter(clock, 0.5, 2) // burst 2, one token every 2s

	calls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	keyFunc := func(r *http.Request) string { return r.Header.Get("X-Test-Key") }
	h := l.Middleware(keyFunc)(next)

	// The first two requests consume the burst and report remaining tokens.
	for i, wantRemaining := range []string{"1", "0"} {
		rec := serve(h, "alpha")
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200; body = %s", i+1, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get(LimitHeader); got != "2" {
			t.Errorf("request %d: %s = %q, want %q", i+1, LimitHeader, got, "2")
		}
		if got := rec.Header().Get(RemainingHeader); got != wantRemaining {
			t.Errorf("request %d: %s = %q, want %q", i+1, RemainingHeader, got, wantRemaining)
		}
		if got := rec.Header().Get(RetryAfterHeader); got != "" {
			t.Errorf("request %d: %s = %q, want empty on allow", i+1, RetryAfterHeader, got)
		}
	}
	if calls != 2 {
		t.Fatalf("next calls = %d, want 2", calls)
	}

	// The third request is denied; the handler must not run.
	rec := serve(h, "alpha")
	assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
	if got := rec.Header().Get(LimitHeader); got != "2" {
		t.Errorf("%s = %q on 429, want %q", LimitHeader, got, "2")
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("%s = %q on 429, want %q", RemainingHeader, got, "0")
	}
	// One token at 0.5 tokens/sec takes 2 seconds.
	if got := rec.Header().Get(RetryAfterHeader); got != "2" {
		t.Errorf("%s = %q on 429, want %q", RetryAfterHeader, got, "2")
	}
	if calls != 2 {
		t.Fatalf("next calls = %d after denial, want 2", calls)
	}

	// After the refill window one token is available again (2s * 0.5/s = 1);
	// consuming it leaves zero remaining.
	clock.Advance(2 * time.Second)
	rec = serve(h, "alpha")
	if rec.Code != http.StatusOK {
		t.Fatalf("after refill: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(RemainingHeader); got != "0" {
		t.Errorf("after refill: %s = %q, want %q", RemainingHeader, got, "0")
	}
	if calls != 3 {
		t.Fatalf("next calls = %d, want 3", calls)
	}

	// A different key has an independent bucket.
	rec = serve(h, "beta")
	if rec.Code != http.StatusOK {
		t.Fatalf("beta: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(RemainingHeader); got != "1" {
		t.Errorf("beta: %s = %q, want %q", RemainingHeader, got, "1")
	}
	if calls != 4 {
		t.Fatalf("next calls = %d, want 4", calls)
	}
}

func TestMiddlewareFallbackKey(t *testing.T) {
	tests := []struct {
		name    string
		keyFunc KeyFunc
	}{
		{name: "nil key func", keyFunc: nil},
		{name: "empty key from key func", keyFunc: func(*http.Request) string { return "" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clock := newFakeClock()
			l := newTestLimiter(clock, 1, 1)

			calls := 0
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(http.StatusOK)
			})
			h := l.Middleware(tt.keyFunc)(next)

			rec := serve(h, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("first request: status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get(RemainingHeader); got != "0" {
				t.Errorf("%s = %q, want %q", RemainingHeader, got, "0")
			}

			// Requests without a usable key share the fallback bucket.
			rec = serve(h, "")
			assertErrorEnvelope(t, rec, http.StatusTooManyRequests, ExceededCode, ExceededMessage)
			if got := rec.Header().Get(RetryAfterHeader); got != "1" {
				t.Errorf("%s = %q, want %q", RetryAfterHeader, got, "1")
			}
			if calls != 1 {
				t.Fatalf("next calls = %d, want 1", calls)
			}
		})
	}
}

func TestMiddlewareRetryAfterRoundsUp(t *testing.T) {
	clock := newFakeClock()
	l := newTestLimiter(clock, 0.25, 1) // burst 1, one token every 4s

	calls := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	})
	h := l.Middleware(func(*http.Request) string { return "key" })(next)

	// Drain the single token.
	if rec := serve(h, ""); rec.Code != http.StatusOK {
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
			rec := serve(h, "")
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
