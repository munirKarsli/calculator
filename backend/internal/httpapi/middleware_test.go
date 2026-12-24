package httpapi

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

func TestRecovererReturns500JSONAndLogsPanic(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	h := Recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom: internal secret detail")
	}))
	rec := doRequest(h, http.MethodGet, "/boom", nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
		t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
	}
	wantJSONBody(t, rec, `{"error":{"code":"internal_error","message":"Internal server error"}}`)

	// Panic details must stay out of the response.
	for _, leak := range []string{"boom", "secret", "goroutine"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("response body leaked %q: %s", leak, rec.Body.String())
		}
	}

	// The panic value and stack trace must be logged for operators.
	logOutput := logs.String()
	for _, want := range []string{"panic recovered", "boom: internal secret detail", "goroutine", "/boom"} {
		if !strings.Contains(logOutput, want) {
			t.Errorf("logs missing %q: %s", want, logOutput)
		}
	}
}

func TestRecovererAfterPartialWriteOnlyLogs(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	h := Recoverer(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("partial"))
		panic("late panic")
	}))
	rec := doRequest(h, http.MethodGet, "/partial", nil)

	// The response already started, so the status and body are left alone.
	if rec.Code != http.StatusAccepted {
		t.Errorf("status = %d, want 202", rec.Code)
	}
	if got := rec.Body.String(); got != "partial" {
		t.Errorf("body = %q, want %q", got, "partial")
	}
	if !strings.Contains(logs.String(), "late panic") {
		t.Errorf("logs missing panic value: %s", logs.String())
	}
}

func TestRecovererWithCORSHeaders(t *testing.T) {
	const origin = "http://localhost:5173"
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	panicHandler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	// Mirrors the router order: CORS wraps the recoverer so even recovered
	// panics carry CORS headers for allowed origins.
	h := CORS(testOrigins)(Recoverer(logger)(panicHandler))
	rec := doRequest(h, http.MethodGet, "/api/v1/ping", map[string]string{"Origin": origin})

	decodeError(t, rec, http.StatusInternalServerError, "internal_error", "Internal server error")
	assertCORSAllowed(t, rec, origin)
	assertCORSExposes(t, rec)
}

func TestRequestIDAndRequestLogging(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	// 1. Incoming request IDs are preserved and echoed on the response.
	rec := doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{"X-Request-Id": "req-123"})
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz: status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("X-Request-Id"); got != "req-123" {
		t.Errorf("X-Request-Id = %q, want %q", got, "req-123")
	}

	// 2. Without an incoming ID one is generated, echoed, and logged.
	rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
	if rec.Code != http.StatusOK {
		t.Fatalf("ping: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	generatedID := rec.Header().Get("X-Request-Id")
	if generatedID == "" {
		t.Fatal("generated X-Request-Id response header is empty")
	}

	// 3. Failed auth is logged too, and no presented key may reach the logs.
	const wrongKey = "wrong-secret-key"
	rec = doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": wrongKey})
	decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")

	logOutput := env.logs.String()
	if strings.Contains(logOutput, testAPIKey) {
		t.Errorf("logs contain the configured API key: %s", logOutput)
	}
	if strings.Contains(logOutput, wrongKey) {
		t.Errorf("logs contain a presented API key: %s", logOutput)
	}

	entries := decodeLogEntries(t, env.logs.Bytes())
	if len(entries) != 3 {
		t.Fatalf("got %d log entries, want 3: %s", len(entries), logOutput)
	}
	for i, entry := range entries {
		if entry["msg"] != "http request" {
			t.Errorf("entry %d: msg = %v, want %q", i, entry["msg"], "http request")
		}
		if entry["method"] != http.MethodGet {
			t.Errorf("entry %d: method = %v, want GET", i, entry["method"])
		}
	}

	if entries[0]["path"] != "/healthz" || entries[0]["status"] != float64(http.StatusOK) || entries[0]["request_id"] != "req-123" {
		t.Errorf("entry 0 = %v, want path /healthz, status 200, request_id req-123", entries[0])
	}
	if entries[1]["path"] != "/api/v1/ping" || entries[1]["status"] != float64(http.StatusOK) || entries[1]["request_id"] != generatedID {
		t.Errorf("entry 1 = %v, want path /api/v1/ping, status 200, request_id %q", entries[1], generatedID)
	}
	if entries[2]["path"] != "/api/v1/ping" || entries[2]["status"] != float64(http.StatusUnauthorized) {
		t.Errorf("entry 2 = %v, want path /api/v1/ping, status 401", entries[2])
	}
	if id, _ := entries[2]["request_id"].(string); id == "" {
		t.Errorf("entry 2: request_id = %v, want non-empty", entries[2]["request_id"])
	}
}

func TestRequestLoggerRecordsImplicitStatus(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Writing without WriteHeader implies 200.
		_, _ = w.Write([]byte("ok"))
	}))

	rec := doRequest(h, http.MethodGet, "/implicit", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	entries := decodeLogEntries(t, logs.Bytes())
	if len(entries) != 1 {
		t.Fatalf("got %d log entries, want 1", len(entries))
	}
	entry := entries[0]
	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("status = %v, want 200", entry["status"])
	}
	if entry["bytes"] != float64(len("ok")) {
		t.Errorf("bytes = %v, want %d", entry["bytes"], len("ok"))
	}
}

func TestCORSRejectsPartialOriginMatch(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	// Origins are matched exactly, never by prefix or substring.
	for _, origin := range []string{
		"http://localhost:5173.evil.example",
		"http://localhost:51730",
		"https://localhost:5173",
		"http://localhost:5173/",
	} {
		rec := doRequest(env.handler, http.MethodGet, "/healthz", map[string]string{"Origin": origin})
		if rec.Code != http.StatusOK {
			t.Fatalf("origin %q: status = %d, want 200", origin, rec.Code)
		}
		assertNoCORSHeaders(t, rec)
	}
}

func TestCORSPreflightRequiresAccessControlRequestMethod(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)
	const origin = "http://localhost:5173"

	// OPTIONS + Origin alone is not a preflight: it is processed as a normal
	// request (405 for GET-only /healthz) but still carries CORS headers.
	rec := doRequest(env.handler, http.MethodOptions, "/healthz", map[string]string{"Origin": origin})
	decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	assertCORSAllowed(t, rec, origin)
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "" {
		t.Errorf("Access-Control-Allow-Methods = %q on non-preflight OPTIONS, want empty", got)
	}
}
