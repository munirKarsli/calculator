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
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
	"github.com/munirkarsli/calculator/backend/internal/resultcache"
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

// TestMiddlewareStackPanicProducesLogged500 runs the real global middleware
// stack (RequestID -> RequestLogger -> CORS -> Recoverer) over a panicking
// handler. It verifies the 500 envelope, CORS headers, request ID propagation,
// and that both the panic and the 500 access log are emitted without leaking
// panic details to the client.
func TestMiddlewareStackPanicProducesLogged500(t *testing.T) {
	const (
		origin    = "http://localhost:5173"
		requestID = "panic-req-1"
	)
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	stack := RequestID(RequestLogger(logger)(CORS(testOrigins)(Recoverer(logger)(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("stack boom: secret detail")
		}),
	))))

	rec := doRequest(stack, http.MethodGet, "/api/v1/panic", map[string]string{
		"Origin":       origin,
		"X-Request-Id": requestID,
	})

	decodeError(t, rec, http.StatusInternalServerError, "internal_error", "Internal server error")
	assertCORSAllowed(t, rec, origin)
	assertCORSExposes(t, rec)
	if got := rec.Header().Get("X-Request-Id"); got != requestID {
		t.Errorf("X-Request-Id = %q, want %q", got, requestID)
	}
	for _, leak := range []string{"stack boom", "secret detail", "goroutine"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("response body leaked %q: %s", leak, rec.Body.String())
		}
	}

	entries := decodeLogEntries(t, logs.Bytes())
	var panicEntry, accessEntry map[string]any
	for _, entry := range entries {
		switch entry["msg"] {
		case "panic recovered":
			panicEntry = entry
		case "http request":
			accessEntry = entry
		}
	}
	if panicEntry == nil {
		t.Fatalf("missing panic log entry; logs: %s", logs.String())
	}
	if panicEntry["panic"] != "stack boom: secret detail" {
		t.Errorf("panic log panic = %v, want panic value", panicEntry["panic"])
	}
	if panicEntry["request_id"] != requestID {
		t.Errorf("panic log request_id = %v, want %q", panicEntry["request_id"], requestID)
	}
	if stack, _ := panicEntry["stack"].(string); !strings.Contains(stack, "goroutine") {
		t.Errorf("panic log stack = %q, want a stack trace", stack)
	}
	if accessEntry == nil {
		t.Fatalf("missing access log entry; logs: %s", logs.String())
	}
	if accessEntry["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("access log status = %v, want 500", accessEntry["status"])
	}
	if accessEntry["path"] != "/api/v1/panic" {
		t.Errorf("access log path = %v, want /api/v1/panic", accessEntry["path"])
	}
	if accessEntry["request_id"] != requestID {
		t.Errorf("access log request_id = %v, want %q", accessEntry["request_id"], requestID)
	}
}

// TestNilLoggerDefaultsToSlogDefault checks the documented fallback for every
// middleware/router entry point that accepts a *slog.Logger: a nil logger uses
// slog.Default() instead of panicking. It also covers the status-200 fallback
// for a handler that writes neither a header nor a body.
func TestNilLoggerDefaultsToSlogDefault(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	t.Run("RequestLogger nil logger and empty handler", func(t *testing.T) {
		logs.Reset()
		h := RequestLogger(nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
		rec := doRequest(h, http.MethodGet, "/empty", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		entries := decodeLogEntries(t, logs.Bytes())
		if len(entries) != 1 {
			t.Fatalf("got %d log entries, want 1", len(entries))
		}
		if entries[0]["msg"] != "http request" || entries[0]["status"] != float64(http.StatusOK) || entries[0]["bytes"] != float64(0) {
			t.Errorf("entry = %v, want http request with status 200 and 0 bytes", entries[0])
		}
	})

	t.Run("Recoverer nil logger", func(t *testing.T) {
		logs.Reset()
		h := Recoverer(nil)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("nil-logger panic")
		}))
		rec := doRequest(h, http.MethodGet, "/panic", nil)
		decodeError(t, rec, http.StatusInternalServerError, "internal_error", "Internal server error")
		if !strings.Contains(logs.String(), "panic recovered") || !strings.Contains(logs.String(), "nil-logger panic") {
			t.Errorf("default logger missing panic entry: %s", logs.String())
		}
	})

	t.Run("NewRouter nil logger", func(t *testing.T) {
		logs.Reset()
		router := NewRouter(Options{
			APIKey:         testAPIKey,
			Limiter:        ratelimit.New(10, time.Minute),
			Cache:          resultcache.New(resultcache.DefaultTTL, resultcache.WithClock(newFakeClock().Now)),
			AllowedOrigins: testOrigins,
		})
		rec := doRequest(router, http.MethodGet, "/healthz", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("health status = %d, want 200", rec.Code)
		}
		entries := decodeLogEntries(t, logs.Bytes())
		if len(entries) != 1 || entries[0]["path"] != "/healthz" {
			t.Errorf("entries = %v, want one /healthz request log", entries)
		}
	})
}

// TestRequestLoggerDoubleWriteHeader pins responseRecorder semantics: only the
// first WriteHeader is forwarded and recorded, matching net/http, while writes
// are still counted.
func TestRequestLoggerDoubleWriteHeader(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	h := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		w.WriteHeader(http.StatusInternalServerError) // ignored: first status wins
		_, _ = w.Write([]byte("created"))
	}))

	rec := doRequest(h, http.MethodGet, "/double", nil)
	if rec.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201", rec.Code)
	}
	if got := rec.Body.String(); got != "created" {
		t.Errorf("body = %q, want %q", got, "created")
	}
	entries := decodeLogEntries(t, logs.Bytes())
	if len(entries) != 1 {
		t.Fatalf("got %d log entries, want 1", len(entries))
	}
	if entries[0]["status"] != float64(http.StatusCreated) || entries[0]["bytes"] != float64(len("created")) {
		t.Errorf("entry = %v, want status 201 and bytes %d", entries[0], len("created"))
	}
}

// TestResponseControllerFlushThroughMiddleware verifies that responseRecorder
// implements Unwrap so http.ResponseController can reach the underlying writer
// through the logging/CORS/recovery wrappers.
func TestResponseControllerFlushThroughMiddleware(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	flushed := false
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("Flush() through middleware error = %v", err)
			return
		}
		flushed = true
	})

	h := RequestLogger(logger)(CORS(testOrigins)(Recoverer(logger)(handler)))
	rec := doRequest(h, http.MethodGet, "/flush", nil)

	if !flushed {
		t.Fatal("handler did not reach Flush")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if !rec.Flushed {
		t.Error("underlying ResponseRecorder was not flushed")
	}
}

// TestRequestLoggerOmitsQueryAndBody pins the logging privacy contract: only
// routing metadata is recorded, never query strings, request bodies, headers,
// or API keys.
func TestRequestLoggerOmitsQueryAndBody(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	if rec := doRequest(env.handler, http.MethodGet, "/healthz?token=query-secret-value", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d, want 200", rec.Code)
	}
	if rec := postCalculate(env, calculateBody(t, "7 * 7"), map[string]string{"X-API-Key": testAPIKey}); rec.Code != http.StatusOK {
		t.Fatalf("calculate status = %d, want 200", rec.Code)
	}

	logOutput := env.logs.String()
	for _, secret := range []string{"query-secret-value", "7 * 7", testAPIKey, "X-API-Key", "Content-Type"} {
		if strings.Contains(logOutput, secret) {
			t.Errorf("logs contain %q: %s", secret, logOutput)
		}
	}

	entries := decodeLogEntries(t, env.logs.Bytes())
	if len(entries) != 2 {
		t.Fatalf("got %d log entries, want 2: %s", len(entries), logOutput)
	}
	allowedKeys := map[string]bool{
		"time": true, "level": true, "msg": true,
		"method": true, "path": true, "status": true, "bytes": true,
		"duration_ms": true, "request_id": true, "remote_addr": true,
	}
	wantPaths := []string{"/healthz", "/api/v1/calculate"}
	for i, entry := range entries {
		if entry["path"] != wantPaths[i] {
			t.Errorf("entry %d: path = %v, want %q (query string must not be logged)", i, entry["path"], wantPaths[i])
		}
		for key := range entry {
			if !allowedKeys[key] {
				t.Errorf("entry %d: unexpected log field %q (possible body/header leak): %v", i, key, entry)
			}
		}
	}
}

// TestCORSOriginListParsing covers normalization of the allowed-origin list:
// blank entries are ignored, entries are trimmed, and wildcard matching still
// requires a request Origin to echo.
func TestCORSOriginListParsing(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	tests := []struct {
		name        string
		origins     []string
		origin      string
		wantAllowed bool
	}{
		{name: "blank entries ignored", origins: []string{"", "   ", "http://allowed.example"}, origin: "http://allowed.example", wantAllowed: true},
		{name: "entries are trimmed", origins: []string{"  http://spaced.example  "}, origin: "http://spaced.example", wantAllowed: true},
		{name: "only blank entries allow nothing", origins: []string{"", "  "}, origin: "http://allowed.example", wantAllowed: false},
		{name: "wildcard among entries allows any origin", origins: []string{"http://localhost:5173", "*"}, origin: "https://any.example", wantAllowed: true},
		{name: "wildcard without request origin sets no headers", origins: []string{"*"}, origin: "", wantAllowed: false},
		{name: "nil list allows nothing", origins: nil, origin: "http://allowed.example", wantAllowed: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := CORS(tt.origins)(okHandler)
			var headers map[string]string
			if tt.origin != "" {
				headers = map[string]string{"Origin": tt.origin}
			}
			rec := doRequest(h, http.MethodGet, "/healthz", headers)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if tt.wantAllowed {
				assertCORSAllowed(t, rec, tt.origin)
				return
			}
			assertNoCORSHeaders(t, rec)
		})
	}
}
