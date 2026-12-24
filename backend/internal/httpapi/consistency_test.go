package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// TestErrorResponsesShareOneEnvelope pins the client-facing error contract
// across every error status the API can return: status code, JSON content type,
// nosniff header, the single {"error":{"code","message"}} envelope with no
// extra fields, CORS headers for an allowed origin, and no internal detail
// leakage on 500.
func TestErrorResponsesShareOneEnvelope(t *testing.T) {
	const origin = "http://localhost:5173"

	env := newTestEnv(t, 100, time.Minute)

	// 429 needs an exhausted bucket for one client IP.
	rateEnv := newTestEnv(t, 1, time.Minute)
	if rec := doRequest(rateEnv.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey}); rec.Code != http.StatusOK {
		t.Fatalf("priming request: status = %d, want 200", rec.Code)
	}

	// 500 needs a panicking handler; mirror the router's global stack ordering.
	var panicLogs bytes.Buffer
	panicLogger := slog.New(slog.NewJSONHandler(&panicLogs, nil))
	panicStack := CORS(testOrigins)(Recoverer(panicLogger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom: secret internal detail")
	})))

	cases := []struct {
		name       string
		rec        *httptest.ResponseRecorder
		wantStatus int
		wantCode   string
		wantMsg    string
	}{
		{
			name:       "400 calculation error",
			rec:        postCalculate(env, calculateBody(t, "1 / 0"), map[string]string{"Origin": origin}),
			wantStatus: http.StatusBadRequest,
			wantCode:   "division_by_zero",
			wantMsg:    "Division by zero at position 3",
		},
		{
			name:       "400 request validation error",
			rec:        postCalculate(env, `{"expression":`, map[string]string{"Origin": origin}),
			wantStatus: http.StatusBadRequest,
			wantCode:   invalidRequestCode,
			wantMsg:    invalidRequestBodyMessage,
		},
		{
			name:       "401 unauthorized",
			rec:        doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"Origin": origin}),
			wantStatus: http.StatusUnauthorized,
			wantCode:   "unauthorized",
			wantMsg:    "Missing or invalid API key",
		},
		{
			name:       "404 not found",
			rec:        doRequest(env.handler, http.MethodGet, "/does-not-exist", map[string]string{"Origin": origin}),
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
			wantMsg:    "Resource not found",
		},
		{
			name:       "405 method not allowed",
			rec:        doRequest(env.handler, http.MethodPost, "/healthz", map[string]string{"Origin": origin}),
			wantStatus: http.StatusMethodNotAllowed,
			wantCode:   "method_not_allowed",
			wantMsg:    "Method not allowed",
		},
		{
			name:       "413 payload too large",
			rec:        doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, strings.Repeat("9", maxCalculateBodyBytes)), calculateHeaders(map[string]string{"Origin": origin})),
			wantStatus: http.StatusRequestEntityTooLarge,
			wantCode:   payloadTooLargeCode,
			wantMsg:    payloadTooLargeMessage,
		},
		{
			name:       "415 unsupported media type",
			rec:        doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, "1 + 1"), map[string]string{"Origin": origin, "X-API-Key": testAPIKey, "Content-Type": "text/plain"}),
			wantStatus: http.StatusUnsupportedMediaType,
			wantCode:   unsupportedMediaTypeCode,
			wantMsg:    unsupportedMediaTypeMessage,
		},
		{
			name:       "429 rate limited",
			rec:        doRequest(rateEnv.handler, http.MethodGet, "/api/v1/ping", map[string]string{"Origin": origin, "X-API-Key": testAPIKey}),
			wantStatus: http.StatusTooManyRequests,
			wantCode:   "rate_limit_exceeded",
			wantMsg:    "Rate limit exceeded. Try again later.",
		},
		{
			name:       "500 panic recovered",
			rec:        doRequest(panicStack, http.MethodGet, "/api/v1/ping", map[string]string{"Origin": origin}),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
			wantMsg:    "Internal server error",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := tc.rec
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
				t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			assertCORSAllowed(t, rec, origin)
			assertCORSExposes(t, rec)

			// Exactly one top-level field: "error".
			var top map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
				t.Fatalf("decode body: %v; body = %s", err, rec.Body.String())
			}
			if len(top) != 1 {
				t.Errorf("top-level fields = %v, want only \"error\"", top)
			}
			rawError, ok := top["error"]
			if !ok {
				t.Fatalf("missing \"error\" field; body = %s", rec.Body.String())
			}

			// The nested error object has exactly code and message.
			var detail map[string]string
			if err := json.Unmarshal(rawError, &detail); err != nil {
				t.Fatalf("decode error object: %v; body = %s", err, rec.Body.String())
			}
			if len(detail) != 2 {
				t.Errorf("error fields = %v, want only code and message", detail)
			}
			if detail["code"] != tc.wantCode {
				t.Errorf("error.code = %q, want %q", detail["code"], tc.wantCode)
			}
			if detail["message"] != tc.wantMsg {
				t.Errorf("error.message = %q, want %q", detail["message"], tc.wantMsg)
			}

			// Internal details must never appear in any error response.
			for _, leak := range []string{"boom", "secret", "goroutine", "panic"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("body leaked %q: %s", leak, rec.Body.String())
				}
			}
		})
	}

	// The 500 path still logs the panic server-side.
	if !strings.Contains(panicLogs.String(), "panic recovered") || !strings.Contains(panicLogs.String(), "boom: secret internal detail") {
		t.Errorf("panic was not logged: %s", panicLogs.String())
	}
}
