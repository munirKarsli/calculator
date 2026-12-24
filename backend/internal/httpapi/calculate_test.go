package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

const calculatePath = "/api/v1/calculate"

// calculateBody marshals an expression into a JSON request body.
func calculateBody(t *testing.T, expression string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"expression": expression})
	if err != nil {
		t.Fatalf("marshal calculate request: %v", err)
	}
	return string(body)
}

// calculateHeaders returns authenticated JSON headers, with optional overrides.
func calculateHeaders(overrides map[string]string) map[string]string {
	headers := map[string]string{
		"Content-Type": "application/json",
		"X-API-Key":    testAPIKey,
	}
	for name, value := range overrides {
		headers[name] = value
	}
	return headers
}

// postCalculate sends an authenticated JSON request to the calculate endpoint.
func postCalculate(env *testEnv, body string, overrides map[string]string) *httptest.ResponseRecorder {
	return doRequestWithBody(env.handler, http.MethodPost, calculatePath, body, calculateHeaders(overrides))
}

// postCalculateUnknownLength sends an authenticated JSON request with an
// unknown Content-Length, like a chunked HTTP/1.1 upload or an HTTP/2 body.
func postCalculateUnknownLength(env *testEnv, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, calculatePath, strings.NewReader(body))
	req.ContentLength = -1
	for name, value := range calculateHeaders(nil) {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	env.handler.ServeHTTP(rec, req)
	return rec
}

// decodeCalculateSuccess asserts a 200 JSON response and decodes it.
func decodeCalculateSuccess(t *testing.T, rec *httptest.ResponseRecorder) calculateResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
		t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
	}
	var got calculateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode calculate response: %v; body = %s", err, rec.Body.String())
	}
	return got
}

// decodeErrorCode asserts the status, JSON content type, error code, and a
// non-empty message, returning the envelope for message assertions.
func decodeErrorCode(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) httpjson.ErrorEnvelope {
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
	if envelope.Error.Code != wantCode {
		t.Errorf("error.code = %q, want %q (message: %q)", envelope.Error.Code, wantCode, envelope.Error.Message)
	}
	if strings.TrimSpace(envelope.Error.Message) == "" {
		t.Error("error.message is empty")
	}
	return envelope
}

// errReader always fails, simulating a client that disconnects while its
// request body is being read.
type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("simulated read failure") }

// TestCalculateNilLogger covers the documented nil-logger fallback of the
// calculate handler: it uses slog.Default() instead of panicking. The router
// always supplies a logger, so this is defense in depth for direct use.
func TestCalculateNilLogger(t *testing.T) {
	h := handleCalculate(nil)

	t.Run("valid request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, calculatePath, strings.NewReader(calculateBody(t, "2 + 2")))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		wantJSONBody(t, rec, `{"expression":"2 + 2","result":4}`)
	})

	t.Run("invalid request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, calculatePath, strings.NewReader(`{"expression":`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		decodeError(t, rec, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
	})
}

func TestCalculateBodyReadError(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	tests := []struct {
		name string
		body io.Reader
	}{
		{name: "error before any bytes", body: errReader{}},
		{name: "error after valid JSON prefix", body: io.MultiReader(strings.NewReader(`{"expression":"1+1"}`), errReader{})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, calculatePath, tt.body)
			req.ContentLength = -1 // unknown length: the body is read through MaxBytesReader
			for name, value := range calculateHeaders(nil) {
				req.Header.Set(name, value)
			}
			rec := httptest.NewRecorder()
			env.handler.ServeHTTP(rec, req)

			decodeError(t, rec, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
		})
	}
}

func TestCalculateExampleResponse(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	rec := postCalculate(env, `{"expression":"(5 + 3) * (10 - 2) / 4"}`, nil)

	// The documented example: echo the exact expression and return 16 (JSON
	// integer formatting, not 16.0 or "16").
	wantJSONBody(t, rec, `{"expression":"(5 + 3) * (10 - 2) / 4","result":16}`)
	decodeCalculateSuccess(t, rec)

	if got := rec.Header().Get(ratelimit.LimitHeader); got != "10" {
		t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "10")
	}
	if got := rec.Header().Get(ratelimit.RemainingHeader); got != "9" {
		t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "9")
	}
}

func TestCalculateExpressions(t *testing.T) {
	// A large limit keeps the table focused on arithmetic, not rate limiting.
	env := newTestEnv(t, 1000, time.Minute)

	tests := []struct {
		name       string
		expression string
		want       float64
	}{
		{"example", "(5 + 3) * (10 - 2) / 4", 16},
		{"nested parentheses", "((2 + 3) * (4 - 1)) / 5", 3},
		{"precedence addition multiplication", "2 + 3 * 4", 14},
		{"parentheses override precedence", "(2 + 3) * 4", 20},
		{"precedence multiplication exponent", "2 * 3 ^ 2", 18},
		{"exponent right associative", "2 ^ 3 ^ 2", 512},
		{"exponent right associative reversed", "2 ^ 2 ^ 3", 256},
		{"unary minus below exponent", "-2 ^ 2", -4},
		{"parenthesized negative base", "(-2) ^ 2", 4},
		{"explicit negative of power", "-(2 ^ 2)", -4},
		{"negative exponent", "2 ^ -3", 0.125},
		{"unary minus and negative exponent", "-2 ^ -2", -0.25},
		{"negative exponent grouping", "2 ^ -3 ^ 2", 0.001953125},
		{"left associative subtraction", "10 - 3 - 2", 5},
		{"left associative division", "8 / 4 / 2", 1},
		{"mixed precedence 1", "2 + 3 * (4 - 1) ^ 2", 29},
		{"mixed precedence 2", "2 * (3 + 4) ^ 2 - sqrt(16) / 2", 96},
		{"decimal fraction", "6 / 4", 1.5},
		{"sqrt", "sqrt(9)", 3},
		{"sqrt of sum", "sqrt(16 + 9)", 5},
		{"nested sqrt", "sqrt(sqrt(16))", 2},
		{"power of sqrt", "sqrt(16) ^ 2", 16},
		{"sqrt in product", "2 * sqrt(9)", 6},
		{"negative sqrt", "-sqrt(9)", -3},
		{"sqrt zero", "sqrt(0)", 0},
		{"irrational sqrt", "sqrt(2)", math.Sqrt(2)},
		{"percent alone", "50%", 0.5},
		{"percent after multiplication", "200 * 10%", 20},
		{"percent before multiplication", "10% * 200", 20},
		{"percent of grouped sum", "(50 + 50)%", 1},
		{"chained percent", "50%%", 0.005},
		{"negative percent", "-50%", -0.5},
		{"percent addition", "5 + 50%", 5.5},
		{"percent subtraction", "200 - 10%", 199.9},
		{"sqrt and percent", "sqrt(9) + 50%", 3.5},
		{"decimal arithmetic", "0.5 + 0.25 * 2", 1},
		{"leading decimal point", ".5 + .5", 1},
		{"trailing decimal point", "5.", 5},
		{"pi-like decimal", "3.14", 3.14},
		{"float representation", "0.1 + 0.2", 0.30000000000000004},
		{"spaces around everything", "  ( 5 + 3 ) * ( 10 - 2 ) / 4  ", 16},
		{"tabs and newlines", "\t2 +\n3 *\t4", 14},
		{"zero to zero power", "0 ^ 0", 1},
		{"zero to positive power", "0 ^ 2", 0},
		{"negative base integer power", "(-2) ^ 3", -8},
		{"negative base negative integer power", "(-2) ^ -2", 0.25},
		{"chained unary minus", "--5", 5},
		{"negative literal in product", "2 * -3", -6},
		{"subtracting a negative", "2--3", 5},
		{"adding a negative", "2+-3", -1},
		{"negated group", "-(2 + 3)", -5},
		{"repeating decimal", "1 / 3", 1.0 / 3.0},
		{"large finite power", "10 ^ 308", 1e308},
		{"large finite product", "10000000000000000 * 10000000000000000", 1e32},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			got := decodeCalculateSuccess(t, rec)

			if got.Expression != tt.expression {
				t.Errorf("expression = %q, want echo %q", got.Expression, tt.expression)
			}
			tolerance := 1e-9 * math.Max(1, math.Abs(tt.want))
			if math.Abs(got.Result-tt.want) > tolerance {
				t.Errorf("result = %v, want %v (expression %q)", got.Result, tt.want, tt.expression)
			}
		})
	}
}

func TestCalculateNormalizesNegativeZero(t *testing.T) {
	env := newTestEnv(t, 100, time.Minute)

	for _, expression := range []string{"-0", "0 * -1", "-(0)", "sqrt(-0)"} {
		t.Run(expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, expression), nil)
			got := decodeCalculateSuccess(t, rec)

			if got.Result != 0 {
				t.Errorf("result = %v, want 0", got.Result)
			}
			if math.Signbit(got.Result) {
				t.Errorf("result = %v has a negative zero sign bit", got.Result)
			}
			if strings.Contains(rec.Body.String(), `"result":-0`) {
				t.Errorf("body %s encoded the result as negative zero", rec.Body.String())
			}
		})
	}
}

func TestCalculateAuth(t *testing.T) {
	// Burst is 1: rejected requests must not consume the single token.
	env := newTestEnv(t, 1, time.Minute)
	body := calculateBody(t, "1 + 1")

	t.Run("missing key is unauthorized before parsing", func(t *testing.T) {
		rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, body, map[string]string{
			"Content-Type": "application/json",
		})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s = %q on 401, want empty", ratelimit.LimitHeader, got)
		}
	})

	t.Run("wrong key is unauthorized", func(t *testing.T) {
		rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, body, map[string]string{
			"Content-Type": "application/json",
			"X-API-Key":    "wrong-key",
		})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
	})

	t.Run("malformed body without a key is still unauthorized", func(t *testing.T) {
		rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, `{"expression":`, map[string]string{
			"Content-Type": "application/json",
		})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
	})

	t.Run("valid key calculates and failed auth consumed no tokens", func(t *testing.T) {
		rec := postCalculate(env, body, nil)
		got := decodeCalculateSuccess(t, rec)
		if got.Result != 2 {
			t.Errorf("result = %v, want 2", got.Result)
		}
		// Burst is 1: the rejected attempts above did not consume the token.
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "0")
		}
	})
}

func TestCalculateRateLimited(t *testing.T) {
	// One token, refilling every 2 seconds. Burst is 1.
	env := newTestEnv(t, 1, 2*time.Second)
	body := calculateBody(t, "1 + 1")

	if rec := postCalculate(env, body, nil); rec.Code != http.StatusOK {
		t.Fatalf("first calculate: status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}

	t.Run("second calculate is rate limited", func(t *testing.T) {
		rec := postCalculate(env, body, map[string]string{"Origin": "http://localhost:5173"})
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
		if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "2" {
			t.Errorf("%s = %q, want %q", ratelimit.RetryAfterHeader, got, "2")
		}
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "1")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "0")
		}
		assertCORSAllowed(t, rec, "http://localhost:5173")
		assertCORSExposes(t, rec)
	})

	t.Run("rate limiting runs before request validation", func(t *testing.T) {
		rec := postCalculate(env, "{", nil)
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	})

	t.Run("ping shares the client IP quota", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	})

	t.Run("refilled bucket allows calculate again", func(t *testing.T) {
		env.clock.Advance(2 * time.Second)
		rec := postCalculate(env, body, nil)
		got := decodeCalculateSuccess(t, rec)
		if got.Result != 2 {
			t.Errorf("result = %v, want 2", got.Result)
		}
	})
}

func TestCalculateCORS(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)
	const origin = "http://localhost:5173"

	t.Run("preflight allows POST with JSON and API key headers", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodOptions, calculatePath, map[string]string{
			"Origin":                         origin,
			"Access-Control-Request-Method":  "POST",
			"Access-Control-Request-Headers": "content-type, x-api-key",
		})
		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204; body = %s", rec.Code, rec.Body.String())
		}
		assertCORSAllowed(t, rec, origin)
		if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, OPTIONS" {
			t.Errorf("Access-Control-Allow-Methods = %q, want %q", got, "GET, POST, OPTIONS")
		}
		if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type, X-API-Key" {
			t.Errorf("Access-Control-Allow-Headers = %q, want %q", got, "Content-Type, X-API-Key")
		}
	})

	t.Run("allowed actual request exposes rate limit headers", func(t *testing.T) {
		rec := postCalculate(env, calculateBody(t, "1 + 1"), map[string]string{"Origin": origin})
		decodeCalculateSuccess(t, rec)
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})

	t.Run("allowed calculation error carries CORS headers", func(t *testing.T) {
		rec := postCalculate(env, calculateBody(t, "1 / 0"), map[string]string{"Origin": origin})
		envelope := decodeErrorCode(t, rec, http.StatusBadRequest, "division_by_zero")
		if !strings.Contains(envelope.Error.Message, "Division by zero") {
			t.Errorf("message = %q, want it to mention division by zero", envelope.Error.Message)
		}
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})

	t.Run("content type error carries CORS headers", func(t *testing.T) {
		rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, "1 + 1"), map[string]string{
			"X-API-Key":    testAPIKey,
			"Content-Type": "text/plain",
			"Origin":       origin,
		})
		decodeError(t, rec, http.StatusUnsupportedMediaType, unsupportedMediaTypeCode, unsupportedMediaTypeMessage)
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})

	t.Run("oversized body error carries CORS headers", func(t *testing.T) {
		body := calculateBody(t, strings.Repeat("9", maxCalculateBodyBytes))
		rec := postCalculate(env, body, map[string]string{"Origin": origin})
		decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
	})

	t.Run("disallowed origin gets no CORS headers", func(t *testing.T) {
		rec := postCalculate(env, calculateBody(t, "1 + 1"), map[string]string{"Origin": "https://evil.example"})
		decodeCalculateSuccess(t, rec)
		assertNoCORSHeaders(t, rec)
	})
}

func TestCalculateRequestValidation(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	tests := []struct {
		name        string
		body        string
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "malformed JSON",
			body:        `{"expression":`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "empty body",
			body:        "",
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "expression is not a string",
			body:        `{"expression": 42}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "unknown field",
			body:        `{"expression":"1 + 1","extra":true}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "two JSON values",
			body:        `{"expression":"1 + 1"}{"expression":"2 + 2"}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "trailing garbage",
			body:        `{"expression":"1 + 1"} junk`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "top-level array",
			body:        `[]`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "top-level string",
			body:        `"hello"`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "top-level number",
			body:        `123`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "top-level boolean",
			body:        `true`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "expression is a boolean",
			body:        `{"expression": true}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "expression is an array",
			body:        `{"expression": ["1+1"]}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "expression is an object",
			body:        `{"expression": {"value": "1+1"}}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "unknown field with null value",
			body:        `{"expression":"1 + 1","extra":null}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "deeply nested value is rejected cleanly",
			body:        `{"expression":` + strings.Repeat("[", 7000) + strings.Repeat("]", 7000) + `}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "missing expression",
			body:        `{}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: missingExpressionMessage,
		},
		{
			name:        "null expression",
			body:        `{"expression": null}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: missingExpressionMessage,
		},
		{
			name:        "duplicate field last value is null",
			body:        `{"expression":"1 + 1","expression":null}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: missingExpressionMessage,
		},
		{
			name:        "top-level null",
			body:        `null`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: missingExpressionMessage,
		},
		{
			name:        "empty expression",
			body:        `{"expression":""}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    "invalid_expression",
			wantMessage: "Expression is empty",
		},
		{
			name:        "whitespace-only expression",
			body:        `{"expression":"  \t\n "}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    "invalid_expression",
			wantMessage: "Expression is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCalculate(env, tt.body, nil)
			decodeError(t, rec, tt.wantStatus, tt.wantCode, tt.wantMessage)
		})
	}
}

func TestCalculateAcceptsWhitespaceAroundJSON(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	rec := postCalculate(env, "  {\"expression\":\"1 + 1\"}\n", nil)
	got := decodeCalculateSuccess(t, rec)
	if got.Expression != "1 + 1" || got.Result != 2 {
		t.Errorf("response = %+v, want expression %q result 2", got, "1 + 1")
	}
}

func TestCalculateContentType(t *testing.T) {
	env := newTestEnv(t, 100, time.Minute)
	body := calculateBody(t, "1 + 1")

	tests := []struct {
		name        string
		contentType string
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{name: "application/json", contentType: "application/json", wantStatus: http.StatusOK},
		{name: "application/json with charset", contentType: "application/json; charset=utf-8", wantStatus: http.StatusOK},
		{name: "media type is case-insensitive", contentType: "Application/JSON", wantStatus: http.StatusOK},
		{name: "charset without space", contentType: "application/json;charset=UTF-8", wantStatus: http.StatusOK},
		{name: "surrounding whitespace", contentType: " application/json ", wantStatus: http.StatusOK},
		{name: "content type omitted", contentType: "", wantStatus: http.StatusOK},
		{
			name:        "text/plain",
			contentType: "text/plain",
			wantStatus:  http.StatusUnsupportedMediaType,
			wantCode:    unsupportedMediaTypeCode,
			wantMessage: unsupportedMediaTypeMessage,
		},
		{
			name:        "form encoded",
			contentType: "application/x-www-form-urlencoded",
			wantStatus:  http.StatusUnsupportedMediaType,
			wantCode:    unsupportedMediaTypeCode,
			wantMessage: unsupportedMediaTypeMessage,
		},
		{
			name:        "malformed content type",
			contentType: "application/json; charset",
			wantStatus:  http.StatusUnsupportedMediaType,
			wantCode:    unsupportedMediaTypeCode,
			wantMessage: unsupportedMediaTypeMessage,
		},
		{
			name:        "json suffix media type is not accepted",
			contentType: "application/ld+json",
			wantStatus:  http.StatusUnsupportedMediaType,
			wantCode:    unsupportedMediaTypeCode,
			wantMessage: unsupportedMediaTypeMessage,
		},
		{
			name:        "json patch media type is not accepted",
			contentType: "application/json-patch+json",
			wantStatus:  http.StatusUnsupportedMediaType,
			wantCode:    unsupportedMediaTypeCode,
			wantMessage: unsupportedMediaTypeMessage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := map[string]string{"X-API-Key": testAPIKey}
			if tt.contentType != "" {
				headers["Content-Type"] = tt.contentType
			}
			rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, body, headers)

			if tt.wantStatus == http.StatusOK {
				got := decodeCalculateSuccess(t, rec)
				if got.Result != 2 {
					t.Errorf("result = %v, want 2", got.Result)
				}
				return
			}
			decodeError(t, rec, tt.wantStatus, tt.wantCode, tt.wantMessage)
		})
	}
}

// calculateBodyOfExactSize builds a valid request whose JSON body is exactly
// size bytes by padding the expression with ignored whitespace.
func calculateBodyOfExactSize(t *testing.T, size int) (expression, body string) {
	t.Helper()
	const base = "1 + 1"
	baseBody := calculateBody(t, base)
	spaces := size - len(baseBody)
	if spaces < 0 {
		t.Fatalf("size %d is smaller than the minimal request (%d bytes)", size, len(baseBody))
	}
	expression = strings.Repeat(" ", spaces) + base
	body = calculateBody(t, expression)
	if len(body) != size {
		t.Fatalf("constructed body length = %d, want %d", len(body), size)
	}
	return expression, body
}

func TestCalculateBodySizeLimit(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	t.Run("oversized valid JSON with declared length returns 413", func(t *testing.T) {
		body := calculateBody(t, strings.Repeat("9", maxCalculateBodyBytes))
		rec := postCalculate(env, body, nil)
		decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
	})

	t.Run("oversized malformed body returns 413, not 400", func(t *testing.T) {
		// The first byte is invalid JSON. The size check must still win.
		body := "x" + strings.Repeat("a", maxCalculateBodyBytes+100)
		rec := postCalculate(env, body, nil)
		decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
	})

	t.Run("oversized body with unknown length returns 413", func(t *testing.T) {
		// Simulates a chunked upload (ContentLength == -1) whose first byte is
		// invalid JSON; MaxBytesReader must catch it while reading the body.
		body := "{" + strings.Repeat(" ", maxCalculateBodyBytes+100)
		rec := postCalculateUnknownLength(env, body)
		decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
	})

	t.Run("exactly the limit is accepted", func(t *testing.T) {
		expression, body := calculateBodyOfExactSize(t, maxCalculateBodyBytes)
		rec := postCalculate(env, body, nil)
		got := decodeCalculateSuccess(t, rec)
		if got.Result != 2 {
			t.Errorf("result = %v, want 2", got.Result)
		}
		if got.Expression != expression {
			t.Error("padded expression was not echoed verbatim")
		}
	})

	t.Run("one byte over the limit returns 413", func(t *testing.T) {
		_, body := calculateBodyOfExactSize(t, maxCalculateBodyBytes+1)

		rec := postCalculate(env, body, nil)
		decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)

		// The same over-limit body with an unknown length must also be 413.
		rec = postCalculateUnknownLength(env, body)
		decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
	})
}

// TestCalculateInvalidUTF8 pins how malformed string encodings are treated:
// Go's JSON decoder replaces invalid bytes and lone surrogates with U+FFFD, and
// the expression engine rejects that character as invalid input (400), never a
// 500. The replacement character counts as one rune for error positions.
func TestCalculateInvalidUTF8(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	tests := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{
			name:        "invalid UTF-8 byte in expression",
			body:        "{\"expression\":\"1 \xff 1\"}",
			wantMessage: "Invalid character '\ufffd' at position 3",
		},
		{
			name:        "lone surrogate escape",
			body:        `{"expression":"\ud800"}`,
			wantMessage: "Invalid character '\ufffd' at position 1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCalculate(env, tt.body, nil)
			decodeError(t, rec, http.StatusBadRequest, "invalid_expression", tt.wantMessage)
		})
	}
}

func TestCalculateExpressionErrors(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	tests := []struct {
		name           string
		expression     string
		wantCode       string
		wantMessageSub string
	}{
		{name: "invalid character", expression: "2 & 3", wantCode: "invalid_expression", wantMessageSub: "Invalid character '&'"},
		{name: "mismatched open parenthesis", expression: "(1 + 2", wantCode: "invalid_expression", wantMessageSub: "Expected ')'"},
		{name: "unclosed outer parenthesis", expression: "((1 + 2) * 3", wantCode: "invalid_expression", wantMessageSub: "Expected ')'"},
		{name: "extra closing parenthesis", expression: "1 + 2)", wantCode: "invalid_expression", wantMessageSub: "Unexpected token ')'"},
		{name: "incomplete binary operator", expression: "2 +", wantCode: "invalid_expression", wantMessageSub: "Unexpected end of expression"},
		{name: "incomplete exponent", expression: "2 ^", wantCode: "invalid_expression", wantMessageSub: "Unexpected end of expression"},
		{name: "only opening parenthesis", expression: "(", wantCode: "invalid_expression", wantMessageSub: "Unexpected end of expression"},
		{name: "invalid operator sequence add multiply", expression: "2 + * 3", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '*'"},
		{name: "invalid operator sequence double multiply", expression: "2 ** 3", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '*'"},
		{name: "invalid operator sequence double power", expression: "2 ^ ^ 3", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '^'"},
		{name: "empty parentheses", expression: "()", wantCode: "invalid_expression", wantMessageSub: "Unexpected token ')'"},
		{name: "leading operator", expression: "* 2", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '*'"},
		{name: "trailing percent prefix", expression: "% 50", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '%'"},
		{name: "missing operator between numbers", expression: "1 2", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '2'"},
		{name: "implicit multiplication via parentheses", expression: "2(3)", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '('"},
		{name: "implicit multiplication via sqrt", expression: "2sqrt(9)", wantCode: "invalid_expression", wantMessageSub: "Unexpected token 'sqrt'"},
		{name: "unary plus unsupported", expression: "+5", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '+'"},
		{name: "double plus unsupported", expression: "2++3", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '+'"},
		{name: "modulo syntax is not supported", expression: "5%2", wantCode: "invalid_expression", wantMessageSub: "Unexpected token '2'"},
		{name: "scientific notation unsupported", expression: "1e3", wantCode: "invalid_expression", wantMessageSub: "Unexpected token"},
		{name: "unknown function", expression: "sin(1)", wantCode: "invalid_expression", wantMessageSub: "Unknown function or identifier 'sin'"},
		{name: "unknown identifier", expression: "x", wantCode: "invalid_expression", wantMessageSub: "Unknown function or identifier 'x'"},
		{name: "sqrt missing parentheses", expression: "sqrt 9", wantCode: "invalid_expression", wantMessageSub: "Expected '(' after 'sqrt'"},
		{name: "sqrt bare", expression: "sqrt", wantCode: "invalid_expression", wantMessageSub: "Expected '(' after 'sqrt'"},
		{name: "sqrt empty argument", expression: "sqrt()", wantCode: "invalid_expression", wantMessageSub: "Unexpected token ')'"},
		{name: "sqrt missing closing parenthesis", expression: "sqrt(9", wantCode: "invalid_expression", wantMessageSub: "Expected ')'"},
		{name: "multiple decimal points", expression: "1.2.3", wantCode: "invalid_expression", wantMessageSub: "multiple decimal points"},
		{name: "double dot literal", expression: "3..2", wantCode: "invalid_expression", wantMessageSub: "multiple decimal points"},
		{name: "lone decimal point", expression: ".", wantCode: "invalid_expression", wantMessageSub: "Invalid number"},
		{name: "division by zero", expression: "1 / 0", wantCode: "division_by_zero", wantMessageSub: "Division by zero"},
		{name: "division by zero from group", expression: "10 / (5 - 5)", wantCode: "division_by_zero", wantMessageSub: "Division by zero"},
		{name: "zero divided by zero", expression: "0 / 0", wantCode: "division_by_zero", wantMessageSub: "Division by zero"},
		{name: "zero to negative power", expression: "0 ^ -1", wantCode: "division_by_zero", wantMessageSub: "zero raised to a negative power"},
		{name: "sqrt of negative", expression: "sqrt(-4)", wantCode: "domain_error", wantMessageSub: "Square root of a negative number"},
		{name: "sqrt of negative expression", expression: "sqrt(1 - 9)", wantCode: "domain_error", wantMessageSub: "Square root of a negative number"},
		{name: "negative base fractional exponent", expression: "(-2) ^ 0.5", wantCode: "domain_error", wantMessageSub: "integer exponent"},
		{name: "negative base rational exponent", expression: "(-8) ^ (1 / 3)", wantCode: "domain_error", wantMessageSub: "integer exponent"},
		{name: "division by zero inside percent", expression: "(1/0)%", wantCode: "division_by_zero", wantMessageSub: "Division by zero"},
		{name: "sqrt domain error inside percent", expression: "(sqrt(-1))%", wantCode: "domain_error", wantMessageSub: "Square root of a negative number"},
		{name: "overflow inside percent", expression: "(10^309)%", wantCode: "numeric_overflow", wantMessageSub: "Numeric overflow"},
		{name: "power overflow", expression: "10 ^ 309", wantCode: "numeric_overflow", wantMessageSub: "Numeric overflow"},
		{name: "multiplication overflow", expression: "10 ^ 308 * 10", wantCode: "numeric_overflow", wantMessageSub: "Numeric overflow"},
		{name: "addition overflow", expression: "10 ^ 308 + 10 ^ 308", wantCode: "numeric_overflow", wantMessageSub: "Numeric overflow"},
		{name: "literal overflow", expression: strings.Repeat("9", 400), wantCode: "numeric_overflow", wantMessageSub: "out of range"},
		{name: "near-limit literal overflow", expression: strings.Repeat("9", 16000), wantCode: "numeric_overflow", wantMessageSub: "out of range"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			envelope := decodeErrorCode(t, rec, http.StatusBadRequest, tt.wantCode)
			if !strings.Contains(envelope.Error.Message, tt.wantMessageSub) {
				t.Errorf("error.message = %q, want it to contain %q", envelope.Error.Message, tt.wantMessageSub)
			}
		})
	}
}

func TestCalculateMethodNotAllowed(t *testing.T) {
	env := newTestEnv(t, 20, time.Minute)

	t.Run("GET with valid key returns 405 and Allow POST", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, calculatePath, map[string]string{"X-API-Key": testAPIKey})
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "POST" {
			t.Errorf("Allow = %q, want %q", got, "POST")
		}
	})

	t.Run("GET without key is unauthorized", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodGet, calculatePath, nil)
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		if got := rec.Header().Get("Allow"); got != "" {
			t.Errorf("Allow = %q on 401, want empty", got)
		}
	})

	t.Run("ping keeps its own Allow header", func(t *testing.T) {
		rec := doRequest(env.handler, http.MethodPost, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
	})
}

// TestCalculateExtensionMethods pins chi's behavior for HTTP methods it does
// not recognise (outside its method map): they are rejected with 405 before the
// /api/v1 group's auth and rate-limit middleware run, so no handler executes
// and no rate-limit headers are set. The Allow header is still present for
// known paths via the router's path fallback. README documents this exception.
func TestCalculateExtensionMethods(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	t.Run("extension method on calculate is 405 without auth or rate headers", func(t *testing.T) {
		rec := doRequest(env.handler, "BREW", calculatePath, nil)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "POST" {
			t.Errorf("Allow = %q, want %q", got, "POST")
		}
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s = %q on extension method, want empty", ratelimit.LimitHeader, got)
		}
	})

	t.Run("extension method on ping is 405 without auth or rate headers", func(t *testing.T) {
		rec := doRequest(env.handler, "BREW", "/api/v1/ping", nil)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "GET" {
			t.Errorf("Allow = %q, want %q", got, "GET")
		}
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s = %q on extension method, want empty", ratelimit.LimitHeader, got)
		}
	})

	t.Run("extension method with allowed origin keeps global CORS headers", func(t *testing.T) {
		const origin = "http://localhost:5173"
		rec := doRequest(env.handler, "BREW", calculatePath, map[string]string{"Origin": origin})
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		assertCORSAllowed(t, rec, origin)
		assertCORSExposes(t, rec)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s = %q on extension method, want empty", ratelimit.LimitHeader, got)
		}
	})

	t.Run("extension method on an unknown path has no Allow header", func(t *testing.T) {
		rec := doRequest(env.handler, "BREW", "/does-not-exist", nil)
		decodeError(t, rec, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		if got := rec.Header().Get("Allow"); got != "" {
			t.Errorf("Allow = %q for unknown path, want empty", got)
		}
	})
}

func TestCalculateDeepNesting(t *testing.T) {
	env := newTestEnv(t, 100, time.Minute)

	tests := []struct {
		name       string
		expression string
		want       float64
	}{
		{"2000 nested parentheses", strings.Repeat("(", 2000) + "2 + 2" + strings.Repeat(")", 2000), 4},
		{"8000 nested parentheses near body limit", strings.Repeat("(", 8000) + "2 + 2" + strings.Repeat(")", 8000), 4},
		{"2000 unary minuses (even)", strings.Repeat("-", 2000) + "5", 5},
		{"16000 unary minuses near body limit", strings.Repeat("-", 16000) + "5", 5},
		{"200 nested square roots", strings.Repeat("sqrt(", 200) + "1" + strings.Repeat(")", 200), 1},
		{"1000 nested square roots", strings.Repeat("sqrt(", 1000) + "1" + strings.Repeat(")", 1000), 1},
		{"1000 left-associative terms", strings.Repeat("1 + ", 1000) + "1", 1001},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			got := decodeCalculateSuccess(t, rec)
			if got.Result != tt.want {
				t.Errorf("result = %v, want %v", got.Result, tt.want)
			}
		})
	}
}

func TestCalculateEchoesDecodedExpression(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	// JSON escapes are decoded before evaluation and echo: \u002b is "+".
	rec := postCalculate(env, `{"expression":"1\u002b1"}`, nil)
	got := decodeCalculateSuccess(t, rec)
	if got.Expression != "1+1" {
		t.Errorf("expression = %q, want decoded %q", got.Expression, "1+1")
	}
	if got.Result != 2 {
		t.Errorf("result = %v, want 2", got.Result)
	}
}

// TestCalculateJSONFieldMatching pins the documented encoding/json behavior:
// field names match case-insensitively and repeated keys use the last value.
// Clients should send the exact lowercase "expression" field.
func TestCalculateJSONFieldMatching(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	tests := []struct {
		name       string
		body       string
		wantExpr   string
		wantResult float64
	}{
		{"capitalized field", `{"Expression":"3 + 3"}`, "3 + 3", 6},
		{"case-variant keys last wins", `{"expression":"1 + 1","Expression":"5 + 5"}`, "5 + 5", 10},
		{"duplicate key last wins", `{"expression":"1 + 1","expression":"4 + 4"}`, "4 + 4", 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postCalculate(env, tt.body, nil)
			got := decodeCalculateSuccess(t, rec)
			if got.Expression != tt.wantExpr || got.Result != tt.wantResult {
				t.Errorf("response = %+v, want expression %q result %v", got, tt.wantExpr, tt.wantResult)
			}
		})
	}
}
