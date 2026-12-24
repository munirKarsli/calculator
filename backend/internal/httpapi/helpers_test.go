package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

const testAPIKey = "test-api-key"

var testOrigins = []string{"http://localhost:5173", "http://127.0.0.1:5173"}

// fakeClock is a manually advanced, concurrency-safe clock so rate limit tests
// never sleep or depend on wall time.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1_700_000_000, 0)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// testEnv bundles a router with its deterministic clock and captured logs.
type testEnv struct {
	handler http.Handler
	clock   *fakeClock
	logs    *bytes.Buffer
}

// newTestEnv builds a router whose token bucket refills at rps with the given
// burst, backed by a fake clock. Optional mutators can override router options
// such as AllowedOrigins before the router is built.
func newTestEnv(t *testing.T, rps float64, burst int, mutate ...func(*Options)) *testEnv {
	t.Helper()

	clock := newFakeClock()
	logs := &bytes.Buffer{}
	opts := Options{
		APIKey:         testAPIKey,
		Limiter:        ratelimit.New(rps, burst, ratelimit.WithClock(clock.Now)),
		AllowedOrigins: append([]string(nil), testOrigins...),
		Logger:         slog.New(slog.NewJSONHandler(logs, nil)),
	}
	for _, fn := range mutate {
		fn(&opts)
	}
	return &testEnv{handler: NewRouter(opts), clock: clock, logs: logs}
}

// doRequest serves one request through h and returns the recorded response.
func doRequest(h http.Handler, method, target string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// doRequestWithBody serves one request with a body through h and returns the
// recorded response.
func doRequestWithBody(h http.Handler, method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// decodeError asserts the status, JSON content type, and standard error
// envelope of a response.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode, wantMessage string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, wantStatus, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
		t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
	}
	var envelope httpjson.ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode error envelope: %v; body = %s", err, rec.Body.String())
	}
	if envelope.Error.Code != wantCode || envelope.Error.Message != wantMessage {
		t.Errorf("error = %+v, want code %q message %q", envelope.Error, wantCode, wantMessage)
	}
}

// wantJSONBody asserts the exact response body.
func wantJSONBody(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
}

// assertCORSAllowed checks the CORS headers for an allowed origin.
func assertCORSAllowed(t *testing.T, rec *httptest.ResponseRecorder, origin string) {
	t.Helper()
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Errorf("Access-Control-Allow-Origin = %q, want echoed origin %q", got, origin)
	}
	if !headerHasToken(rec.Header().Values("Vary"), "Origin") {
		t.Errorf("Vary = %q, want it to contain Origin", rec.Header().Values("Vary"))
	}
}

// assertCORSExposes checks that allowed actual responses expose the rate limit
// and request metadata headers to browser clients (notably Retry-After).
func assertCORSExposes(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Access-Control-Expose-Headers"); got != corsExposeHeaders {
		t.Errorf("Access-Control-Expose-Headers = %q, want %q", got, corsExposeHeaders)
	}
}

// assertNoCORSHeaders checks that no CORS response headers were set.
func assertNoCORSHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for _, name := range []string{
		"Access-Control-Allow-Origin",
		"Access-Control-Allow-Methods",
		"Access-Control-Allow-Headers",
		"Access-Control-Expose-Headers",
		"Access-Control-Max-Age",
	} {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("%s = %q, want empty", name, got)
		}
	}
	if headerHasToken(rec.Header().Values("Vary"), "Origin") {
		t.Errorf("Vary = %q, want no Origin token", rec.Header().Values("Vary"))
	}
}

// headerHasToken reports whether any comma-separated token in values equals
// token, ignoring case and surrounding whitespace.
func headerHasToken(values []string, token string) bool {
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if strings.EqualFold(strings.TrimSpace(part), token) {
				return true
			}
		}
	}
	return false
}

// decodeLogEntries parses one JSON slog entry per line.
func decodeLogEntries(t *testing.T, data []byte) []map[string]any {
	t.Helper()

	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}
