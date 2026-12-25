package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
	"github.com/munirkarsli/calculator/backend/internal/resultcache"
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
	clock := newFakeClock()
	h := handleCalculate(nil, resultcache.New(resultcache.DefaultTTL, resultcache.WithClock(clock.Now)))

	t.Run("valid request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, calculatePath, strings.NewReader(calculateBody(t, "2 + 2")))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
		}
		wantJSONBody(t, rec, `{"expression":"2 + 2","result":4,"cached":false}`)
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
	wantJSONBody(t, rec, `{"expression":"(5 + 3) * (10 - 2) / 4","result":16,"cached":false}`)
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
		{"decimal cleanup", "0.1 + 0.2", 0.3},
		{"percent decimal cleanup", "(3*3%)+(4*5%)", 0.29},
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

func TestCalculateNormalizesDecimalResults(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	tests := []struct {
		expression string
		wantResult string // exact JSON fragment: `"result":<number>`
	}{
		{"(3*3%)+(4*5%)", `"result":0.29`},
		{"0.1 + 0.2", `"result":0.3`},
		{"3 * 0.1", `"result":0.3`},
		{"0.1 * 0.1", `"result":0.01`},
		{"1 / 3", `"result":0.333333333333333`},
		{"sqrt(2)", `"result":1.4142135623731`},
		{"0.0000000000001", `"result":1e-13`},
	}

	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			got := decodeCalculateSuccess(t, rec)
			if got.Cached {
				t.Errorf("cached = true, want false on first evaluation")
			}
			if !strings.Contains(rec.Body.String(), tt.wantResult) {
				t.Errorf("body = %s, want substring %s", rec.Body.String(), tt.wantResult)
			}
		})
	}

	// A cache hit returns the same normalized number, not the raw float. Use a
	// fresh environment so the expression has not already been cached above.
	cacheEnv := newTestEnv(t, 1000, time.Minute)
	expression := "(3*3%)+(4*5%)"
	first := postCalculate(cacheEnv, calculateBody(t, expression), nil)
	if got := decodeCalculateSuccess(t, first); got.Cached {
		t.Fatalf("first request cached = true, want false")
	}
	second := postCalculate(cacheEnv, calculateBody(t, expression), nil)
	got := decodeCalculateSuccess(t, second)
	if !got.Cached {
		t.Fatalf("second request cached = false, want true")
	}
	if !strings.Contains(second.Body.String(), `"result":0.29`) {
		t.Errorf("cached body = %s, want substring %q", second.Body.String(), `"result":0.29`)
	}
}

func TestCalculateInexactIntegerPrecision(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	tests := []struct {
		expression string
		wantCode   string
		wantMsg    string
	}{
		{"9007199254740992+1", "inexact_result", "Exact integer result is not representable in float64 at position 17"},
		{"9007199254740992+3", "inexact_result", "Exact integer result is not representable in float64 at position 17"},
		{"9007199254740991*3", "inexact_result", "Exact integer result is not representable in float64 at position 17"},
		{"10000000000000000+1", "inexact_result", "Exact integer result is not representable in float64 at position 18"},
		{"-9007199254740992-1", "inexact_result", "Exact integer result is not representable in float64 at position 18"},
		{"2^53+1", "inexact_result", "Exact integer result is not representable in float64 at position 5"},
		{"9007199254740993", "inexact_result", "Integer literal is not exactly representable in float64 at position 1"},
		{"1 + 9007199254740993", "inexact_result", "Integer literal is not exactly representable in float64 at position 5"},
	}

	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			decodeError(t, rec, http.StatusBadRequest, tt.wantCode, tt.wantMsg)
			if _, ok := env.cache.Get(tt.expression); ok {
				t.Errorf("cache contains %q after an inexact_result error; errors must not be cached", tt.expression)
			}
			if strings.Contains(rec.Body.String(), `"cached"`) {
				t.Errorf("error body %s contains cached; errors must not carry cached", rec.Body.String())
			}
		})
	}

	// Repeating the same expression returns the same error and never a cached
	// success.
	expression := "9007199254740992+1"
	body := calculateBody(t, expression)
	first := postCalculate(env, body, nil)
	second := postCalculate(env, body, nil)
	firstErr := decodeErrorCode(t, first, http.StatusBadRequest, "inexact_result")
	secondErr := decodeErrorCode(t, second, http.StatusBadRequest, "inexact_result")
	if firstErr.Error.Message != secondErr.Error.Message {
		t.Errorf("repeated error message changed: %q then %q", firstErr.Error.Message, secondErr.Error.Message)
	}
	if strings.Contains(second.Body.String(), `"cached"`) {
		t.Errorf("repeated error body %s contains cached", second.Body.String())
	}
}

func TestCalculateExactIntegerResults(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	tests := []struct {
		expression string
		want       string // exact JSON result fragment
	}{
		{"9007199254740991", `"result":9007199254740991`},
		{"9007199254740992", `"result":9007199254740992`},
		{"9007199254740994", `"result":9007199254740994`},
		{"9007199254740991+1", `"result":9007199254740992`},
		{"9007199254740992+0", `"result":9007199254740992`},
		{"9007199254740992+2", `"result":9007199254740994`},
		{"9007199254740992+4", `"result":9007199254740996`},
		{"9007199254740992-1", `"result":9007199254740991`},
		{"9007199254740992*2", `"result":18014398509481984`},
		{"9007199254740992*3", `"result":27021597764222976`},
		{"1234567890123456", `"result":1234567890123456`},
		{"10000000000000000+2", `"result":10000000000000002`},
		{"9007199254740994/2", `"result":4503599627370497`},
		{"100000000000000000000%", `"result":1000000000000000000`},
	}

	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			if got := decodeCalculateSuccess(t, rec).Expression; got != tt.expression {
				t.Errorf("expression = %q, want echo %q", got, tt.expression)
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("body = %s, want substring %s", rec.Body.String(), tt.want)
			}
		})
	}

	// Exact integer results are cached and returned identically on a hit.
	cacheEnv := newTestEnv(t, 1000, time.Minute)
	expression := "9007199254740992+2"
	first := postCalculate(cacheEnv, calculateBody(t, expression), nil)
	if got := decodeCalculateSuccess(t, first); got.Cached {
		t.Fatalf("first request cached = true, want false")
	}
	if !strings.Contains(first.Body.String(), `"result":9007199254740994`) {
		t.Errorf("first body = %s, want exact integer 9007199254740994", first.Body.String())
	}
	second := postCalculate(cacheEnv, calculateBody(t, expression), nil)
	if got := decodeCalculateSuccess(t, second); !got.Cached {
		t.Fatalf("second request cached = false, want true")
	}
	if !strings.Contains(second.Body.String(), `"result":9007199254740994`) {
		t.Errorf("cached body = %s, want exact integer 9007199254740994", second.Body.String())
	}
}

func TestCalculatePreservesLargeFloatApproximations(t *testing.T) {
	env := newTestEnv(t, 1000, time.Minute)

	// Values at or above 1e21 keep the existing scientific float64
	// approximation behavior instead of returning inexact_result.
	tests := []struct {
		expression string
		want       string
	}{
		{"10000000000000000*10000000000000000", `"result":1e+32`},
		{"2^100", `"result":1.26765060022823e+30`},
		{"10^308", `"result":1e+308`},
	}
	for _, tt := range tests {
		t.Run(tt.expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("body = %s, want substring %s", rec.Body.String(), tt.want)
			}
		})
	}
}

// TestCalculateDecimalPrecisionContract defines the API-level decimal
// precision contract. Terminating decimal arithmetic, terminating division,
// perfect-square roots, and integer-valued roots/powers are asserted as exact
// JSON number fragments. Repeating division, irrational roots, and non-integer
// exponentiation are asserted within a defined relative tolerance of 1e-14 of a
// high-precision/reference value (1e-14 absolute for a zero reference) and also
// pinned to their normalized 15-significant-digit JSON strings.
func TestCalculateDecimalPrecisionContract(t *testing.T) {
	env := newTestEnv(t, 2000, time.Minute)

	exact := []struct {
		expression string
		want       string
	}{
		// Decimal addition, subtraction, multiplication.
		{"0.1+0.2", `"result":0.3`},
		{"0.1+0.7", `"result":0.8`},
		{"0.3+0.6", `"result":0.9`},
		{"0.1+0.2+0.3", `"result":0.6`},
		{"1.1+2.2", `"result":3.3`},
		{"1.005+2.005", `"result":3.01`},
		{"0.1-0.3", `"result":-0.2`},
		{"1.0-0.9", `"result":0.1`},
		{"0.1*0.2", `"result":0.02`},
		{"1.1*1.1", `"result":1.21`},
		{"0.1*0.2*0.3", `"result":0.006`},
		// Terminating division.
		{"1/8", `"result":0.125`},
		{"7/2", `"result":3.5`},
		{"1/100", `"result":0.01`},
		{"6/4", `"result":1.5`},
		{"3/8", `"result":0.375`},
		{"1.25/0.5", `"result":2.5`},
		// Exact roots and integer-valued powers.
		{"sqrt(0.25)", `"result":0.5`},
		{"sqrt(16)", `"result":4`},
		{"4^0.5", `"result":2`},
		{"9^0.5", `"result":3`},
		{"sqrt(2)^2", `"result":2`},
		{"2^3", `"result":8`},
		{"2^-3", `"result":0.125`},
		{"2^0", `"result":1`},
		{"1.5^2", `"result":2.25`},
		{"(-2)^3", `"result":-8`},
	}
	for _, tt := range exact {
		t.Run("exact "+tt.expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			if got := decodeCalculateSuccess(t, rec).Expression; got != tt.expression {
				t.Errorf("expression = %q, want echo %q", got, tt.expression)
			}
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("body = %s, want exact decimal fragment %s", rec.Body.String(), tt.want)
			}
		})
	}

	approx := []struct {
		expression string
		reference  float64
		want       string
	}{
		// Repeating division.
		{"1/3", 1.0 / 3.0, `"result":0.333333333333333`},
		{"2/3", 2.0 / 3.0, `"result":0.666666666666667`},
		{"1/7", 1.0 / 7.0, `"result":0.142857142857143`},
		{"10/3", 10.0 / 3.0, `"result":3.33333333333333`},
		{"1/6", 1.0 / 6.0, `"result":0.166666666666667`},
		{"22/7", 22.0 / 7.0, `"result":3.14285714285714`},
		{"1/9", 1.0 / 9.0, `"result":0.111111111111111`},
		// Irrational roots and non-integer exponents.
		{"sqrt(2)", math.Sqrt(2), `"result":1.4142135623731`},
		{"sqrt(3)", math.Sqrt(3), `"result":1.73205080756888`},
		{"sqrt(5)", math.Sqrt(5), `"result":2.23606797749979`},
		{"sqrt(10)", math.Sqrt(10), `"result":3.16227766016838`},
		{"sqrt(0.5)", math.Sqrt(0.5), `"result":0.707106781186548`},
		{"2^0.5", math.Sqrt(2), `"result":1.4142135623731`},
		{"10^0.5", math.Sqrt(10), `"result":3.16227766016838`},
		{"2^1.5", 2 * math.Sqrt(2), `"result":2.82842712474619`},
		{"2^-0.5", math.Sqrt(0.5), `"result":0.707106781186547`},
		{"3^2.5", 9 * math.Sqrt(3), `"result":15.5884572681199`},
		{"2^0.1", 1.0717734625362931, `"result":1.07177346253629`},
		{"10^0.1", 1.2589254117941673, `"result":1.25892541179417`},
		{"2^(1/3)", 1.2599210498948732, `"result":1.25992104989487`},
		{"2^100", math.Ldexp(1, 100), `"result":1.26765060022823e+30`},
		{"10^308", 1e308, `"result":1e+308`},
	}

	for _, tt := range approx {
		t.Run("approx "+tt.expression, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, tt.expression), nil)
			got := decodeCalculateSuccess(t, rec)
			if !strings.Contains(rec.Body.String(), tt.want) {
				t.Errorf("body = %s, want normalized fragment %s", rec.Body.String(), tt.want)
			}
			allowed := 1e-14
			kind := "absolute"
			if tt.reference != 0 {
				allowed = 1e-14 * math.Abs(tt.reference)
				kind = "relative"
			}
			if diff := math.Abs(got.Result - tt.reference); math.IsNaN(diff) || diff > allowed {
				t.Errorf("%s result = %.17g, reference %.17g: |diff| = %g exceeds defined %s tolerance %g",
					tt.expression, got.Result, tt.reference, diff, kind, allowed)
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
			name:        "whitespace-only body",
			body:        "  \n\t ",
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "invalid UTF-8 outside JSON string",
			body:        "{\"expression\":\"1+1\"}\xff",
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
			name:        "duplicate field first value wrong type",
			body:        `{"expression":42,"expression":"1 + 1"}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
		},
		{
			name:        "duplicate field last value wrong type",
			body:        `{"expression":"1 + 1","expression":42}`,
			wantStatus:  http.StatusBadRequest,
			wantCode:    invalidRequestCode,
			wantMessage: invalidRequestBodyMessage,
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
		{
			name:        "valid surrogate pair decodes to one rune",
			body:        `{"expression":"\ud83d\ude00"}`,
			wantMessage: "Invalid character '😀' at position 1",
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

// assertCachedBodyShape checks the successful calculate response contract: 200
// JSON with exactly expression, result, and a JSON-boolean cached field.
func assertCachedBodyShape(t *testing.T, rec *httptest.ResponseRecorder, wantExpression string, wantResult float64, wantCached bool) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
		t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode body: %v; body = %s", err, rec.Body.String())
	}
	if len(raw) != 3 {
		t.Errorf("top-level fields = %v, want exactly expression, result, cached", raw)
	}
	for _, key := range []string{"expression", "result", "cached"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("response missing %q; body = %s", key, rec.Body.String())
		}
	}

	var got struct {
		Expression string  `json:"expression"`
		Result     float64 `json:"result"`
		Cached     *bool   `json:"cached"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v; body = %s", err, rec.Body.String())
	}
	if got.Expression != wantExpression {
		t.Errorf("expression = %q, want %q", got.Expression, wantExpression)
	}
	if got.Result != wantResult {
		t.Errorf("result = %v, want %v", got.Result, wantResult)
	}
	if got.Cached == nil {
		t.Errorf("cached = null/absent, want JSON boolean %v", wantCached)
	} else if *got.Cached != wantCached {
		t.Errorf("cached = %v, want %v", *got.Cached, wantCached)
	}
}

// assertErrorHasNoCachedField checks that error envelopes keep their original
// shape: only "error", with no "cached" field (errors never enter the cache).
func assertErrorHasNoCachedField(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var top map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
		t.Fatalf("decode error body: %v; body = %s", err, rec.Body.String())
	}
	if len(top) != 1 {
		t.Errorf("error top-level fields = %v, want only error", top)
	}
	if _, ok := top["error"]; !ok {
		t.Errorf("error response missing error field; body = %s", rec.Body.String())
	}
	if _, ok := top["cached"]; ok {
		t.Errorf("error response includes cached field; body = %s", rec.Body.String())
	}
}

// TestCalculateCacheMissThenHit pins the first-miss/second-hit flow, the exact
// response JSON for both, and that a cache hit still runs auth, rate limiting,
// and CORS middleware and draws from the client's quota.
func TestCalculateCacheMissThenHit(t *testing.T) {
	const (
		expr   = "6 * 7"
		origin = "http://localhost:5173"
	)
	env := newTestEnv(t, 10, time.Minute)

	first := postCalculate(env, calculateBody(t, expr), nil)
	wantJSONBody(t, first, `{"expression":"6 * 7","result":42,"cached":false}`)
	assertCachedBodyShape(t, first, expr, 42, false)
	if got := first.Header().Get(ratelimit.LimitHeader); got != "10" {
		t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "10")
	}
	if got := first.Header().Get(ratelimit.RemainingHeader); got != "9" {
		t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "9")
	}
	if result, ok := env.cache.Get(expr); !ok || result != 42 {
		t.Errorf("cache after miss = (%v, %v), want (42, true)", result, ok)
	}

	// The cached hit echoes the current request expression and carries CORS
	// headers and rate-limit accounting.
	second := postCalculate(env, calculateBody(t, expr), map[string]string{"Origin": origin})
	wantJSONBody(t, second, `{"expression":"6 * 7","result":42,"cached":true}`)
	assertCachedBodyShape(t, second, expr, 42, true)
	if got := second.Header().Get(ratelimit.LimitHeader); got != "10" {
		t.Errorf("hit %s = %q, want %q", ratelimit.LimitHeader, got, "10")
	}
	if got := second.Header().Get(ratelimit.RemainingHeader); got != "8" {
		t.Errorf("hit %s = %q, want %q (hits consume quota)", ratelimit.RemainingHeader, got, "8")
	}
	assertCORSAllowed(t, second, origin)
	assertCORSExposes(t, second)
	if result, ok := env.cache.Get(expr); !ok || result != 42 {
		t.Errorf("cache after hit = (%v, %v), want (42, true)", result, ok)
	}
}

// TestCalculateCacheHitBypassesEvaluation pre-seeds the cache with sentinel
// values that differ from the real math (and, for a semantically invalid
// expression, from anything evaluation could return). A hit must return the
// stored value with cached:true without evaluating.
func TestCalculateCacheHitBypassesEvaluation(t *testing.T) {
	t.Run("valid expression returns sentinel", func(t *testing.T) {
		env := newTestEnv(t, 10, time.Minute)
		env.cache.Set("1 + 1", 99) // real math would be 2

		rec := postCalculate(env, calculateBody(t, "1 + 1"), nil)
		wantJSONBody(t, rec, `{"expression":"1 + 1","result":99,"cached":true}`)
		assertCachedBodyShape(t, rec, "1 + 1", 99, true)
		if got, ok := env.cache.Get("1 + 1"); !ok || got != 99 {
			t.Errorf("cache after hit = (%v, %v), want (99, true)", got, ok)
		}
	})

	t.Run("syntactically valid error expression is not evaluated on a hit", func(t *testing.T) {
		// Compile succeeds for "sqrt(-4)" and the cache is consulted before
		// Evaluate, so a pre-seeded entry is a hit even though evaluation would
		// report domain_error. (Normal request flow never stores failing results.)
		env := newTestEnv(t, 10, time.Minute)
		env.cache.Set("sqrt(-4)", 123)

		rec := postCalculate(env, calculateBody(t, "sqrt(-4)"), nil)
		wantJSONBody(t, rec, `{"expression":"sqrt(-4)","result":123,"cached":true}`)
		assertCachedBodyShape(t, rec, "sqrt(-4)", 123, true)
	})
}

// TestCalculateCacheTTLAndNoRefreshOnHit pins the 5-minute TTL end to end:
// hits do not extend it, exactly 5m after the storing request is a miss, and
// that miss stores a fresh entry with its own 5-minute TTL.
func TestCalculateCacheTTLAndNoRefreshOnHit(t *testing.T) {
	const expr = "8 * 8"
	env := newTestEnv(t, 20, time.Minute)

	first := postCalculate(env, calculateBody(t, expr), nil)
	assertCachedBodyShape(t, first, expr, 64, false)

	// Hits at 4m and 4m59.999999999s must not refresh the TTL.
	env.clock.Advance(4 * time.Minute)
	assertCachedBodyShape(t, postCalculate(env, calculateBody(t, expr), nil), expr, 64, true)

	env.clock.Advance(time.Minute - time.Nanosecond)
	assertCachedBodyShape(t, postCalculate(env, calculateBody(t, expr), nil), expr, 64, true)

	// Exactly 5m after the original Set: expired -> evaluated and re-stored.
	env.clock.Advance(time.Nanosecond)
	expired := postCalculate(env, calculateBody(t, expr), nil)
	wantJSONBody(t, expired, `{"expression":"8 * 8","result":64,"cached":false}`)
	assertCachedBodyShape(t, expired, expr, 64, false)

	// The miss just stored a fresh 5m entry.
	again := postCalculate(env, calculateBody(t, expr), nil)
	assertCachedBodyShape(t, again, expr, 64, true)

	env.clock.Advance(5*time.Minute - time.Nanosecond)
	assertCachedBodyShape(t, postCalculate(env, calculateBody(t, expr), nil), expr, 64, true)
	env.clock.Advance(time.Nanosecond)
	final := postCalculate(env, calculateBody(t, expr), nil)
	assertCachedBodyShape(t, final, expr, 64, false)
}

// TestCalculateCacheExactExpressionKeys pins exact-expression keys: whitespace
// variants are independent entries, cached hits echo the current request
// expression, and duplicate JSON keys use the decoder's last-wins value.
func TestCalculateCacheExactExpressionKeys(t *testing.T) {
	const origin = "http://localhost:5173"
	env := newTestEnv(t, 20, time.Minute)

	seeded := []struct {
		expr     string
		sentinel float64
	}{
		{expr: "1+1", sentinel: 11},
		{expr: "1 + 1", sentinel: 22},
		{expr: " 1+1 ", sentinel: 33},
		{expr: "\t1+1\n", sentinel: 44},
	}
	for _, s := range seeded {
		env.cache.Set(s.expr, s.sentinel)
	}
	for _, s := range seeded {
		rec := postCalculate(env, calculateBody(t, s.expr), map[string]string{"Origin": origin})
		assertCachedBodyShape(t, rec, s.expr, s.sentinel, true)
		assertCORSAllowed(t, rec, origin)
		if s.expr == "1 + 1" {
			wantJSONBody(t, rec, `{"expression":"1 + 1","result":22,"cached":true}`)
		}
	}

	// A variant that was not seeded is an independent miss, gets evaluated by
	// the backend, and is cached under its own exact key.
	const unseeded = "1  +  1"
	miss := postCalculate(env, calculateBody(t, unseeded), nil)
	wantJSONBody(t, miss, `{"expression":"1  +  1","result":2,"cached":false}`)
	assertCachedBodyShape(t, miss, unseeded, 2, false)
	hit := postCalculate(env, calculateBody(t, unseeded), nil)
	assertCachedBodyShape(t, hit, unseeded, 2, true)

	// Seeded entries were neither overwritten nor evicted.
	for _, s := range seeded {
		if got, ok := env.cache.Get(s.expr); !ok || got != s.sentinel {
			t.Errorf("cache.Get(%q) = (%v, %v), want (%v, true)", s.expr, got, ok, s.sentinel)
		}
	}
	if got, ok := env.cache.Get(unseeded); !ok || got != 2 {
		t.Errorf("cache.Get(%q) = (%v, %v), want (2, true)", unseeded, got, ok)
	}

	t.Run("duplicate JSON keys use the decoded last value as the cache key", func(t *testing.T) {
		dupEnv := newTestEnv(t, 10, time.Minute)
		dupEnv.cache.Set("4 + 4", 88)

		rec := postCalculate(dupEnv, `{"expression":"1 + 1","expression":"4 + 4"}`, nil)
		wantJSONBody(t, rec, `{"expression":"4 + 4","result":88,"cached":true}`)
		assertCachedBodyShape(t, rec, "4 + 4", 88, true)
		if _, ok := dupEnv.cache.Get("1 + 1"); ok {
			t.Error(`cache contains "1 + 1", want only the decoded last value "4 + 4"`)
		}
	})
}

// TestCalculateCacheLongExpressionKey pins that a near-limit expression is
// stored and served under its exact string (long keys are not truncated).
func TestCalculateCacheLongExpressionKey(t *testing.T) {
	expr := strings.Repeat("(", 8000) + "2 + 2" + strings.Repeat(")", 8000)
	env := newTestEnv(t, 10, time.Minute)

	first := postCalculate(env, calculateBody(t, expr), nil)
	assertCachedBodyShape(t, first, expr, 4, false)

	second := postCalculate(env, calculateBody(t, expr), nil)
	assertCachedBodyShape(t, second, expr, 4, true)
	if got, ok := env.cache.Get(expr); !ok || got != 4 {
		t.Errorf("cache.Get(long expression) = (%v, %v), want (4, true)", got, ok)
	}
}

// TestCalculateCacheNormalizesNegativeZero pins that -0 is normalized to +0 by
// the compiled evaluator before the result is cached: neither the miss nor the
// cached hit may serialize -0, and the stored value is positive zero.
func TestCalculateCacheNormalizesNegativeZero(t *testing.T) {
	env := newTestEnv(t, 10, time.Minute)

	for _, expr := range []string{"-0", "0 * -1", "sqrt(0) * -1"} {
		t.Run(expr, func(t *testing.T) {
			wantMiss := `{"expression":"` + expr + `","result":0,"cached":false}`
			wantHit := `{"expression":"` + expr + `","result":0,"cached":true}`

			first := postCalculate(env, calculateBody(t, expr), nil)
			wantJSONBody(t, first, wantMiss)
			assertCachedBodyShape(t, first, expr, 0, false)
			if strings.Contains(first.Body.String(), `"result":-0`) {
				t.Errorf("miss serialized negative zero: %s", first.Body.String())
			}

			stored, ok := env.cache.Get(expr)
			if !ok || stored != 0 || math.Signbit(stored) {
				t.Errorf("cache.Get(%q) = (%v, %v), want (+0, true)", expr, stored, ok)
			}

			second := postCalculate(env, calculateBody(t, expr), nil)
			wantJSONBody(t, second, wantHit)
			assertCachedBodyShape(t, second, expr, 0, true)
			if strings.Contains(second.Body.String(), `"result":-0`) {
				t.Errorf("cached hit serialized negative zero: %s", second.Body.String())
			}
		})
	}
}

// TestCalculateErrorsAreNeverCached checks every error class — malformed JSON,
// missing/empty expressions, syntax/lexical errors, literal overflow, and
// semantic math errors — returns the unchanged error envelope (no cached field),
// leaves nothing in the cache, and fails identically when repeated.
func TestCalculateErrorsAreNeverCached(t *testing.T) {
	env := newTestEnv(t, 100, time.Minute)
	longLiteral := strings.Repeat("9", 400)

	tests := []struct {
		name       string
		body       string
		probeKey   string
		probe      bool
		wantStatus int
		wantCode   string
	}{
		{name: "malformed JSON", body: `{"expression":`, wantStatus: http.StatusBadRequest, wantCode: invalidRequestCode},
		{name: "missing expression", body: `{}`, wantStatus: http.StatusBadRequest, wantCode: invalidRequestCode},
		{name: "empty expression", body: calculateBody(t, ""), probeKey: "", probe: true, wantStatus: http.StatusBadRequest, wantCode: "invalid_expression"},
		{name: "invalid syntax", body: calculateBody(t, "2 + * 3"), probeKey: "2 + * 3", probe: true, wantStatus: http.StatusBadRequest, wantCode: "invalid_expression"},
		{name: "lone surrogate decodes to replacement char", body: `{"expression":"\ud800"}`, probeKey: "\ufffd", probe: true, wantStatus: http.StatusBadRequest, wantCode: "invalid_expression"},
		{name: "literal overflow", body: calculateBody(t, longLiteral), probeKey: longLiteral, probe: true, wantStatus: http.StatusBadRequest, wantCode: "numeric_overflow"},
		{name: "division by zero", body: calculateBody(t, "1 / 0"), probeKey: "1 / 0", probe: true, wantStatus: http.StatusBadRequest, wantCode: "division_by_zero"},
		{name: "domain error", body: calculateBody(t, "sqrt(-4)"), probeKey: "sqrt(-4)", probe: true, wantStatus: http.StatusBadRequest, wantCode: "domain_error"},
		{name: "overflow", body: calculateBody(t, "10 ^ 309"), probeKey: "10 ^ 309", probe: true, wantStatus: http.StatusBadRequest, wantCode: "numeric_overflow"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for attempt := 1; attempt <= 2; attempt++ {
				rec := postCalculate(env, tt.body, nil)
				decodeErrorCode(t, rec, tt.wantStatus, tt.wantCode)
				assertErrorHasNoCachedField(t, rec)
				if tt.probe {
					if got, ok := env.cache.Get(tt.probeKey); ok {
						t.Errorf("attempt %d: cache.Get(%q) = (%v, true), want miss (errors are never cached)", attempt, tt.probeKey, got)
					}
				}
			}
		})
	}

	// The cache still works for successful results after all those errors.
	miss := postCalculate(env, calculateBody(t, "3 * 3"), nil)
	wantJSONBody(t, miss, `{"expression":"3 * 3","result":9,"cached":false}`)
	hit := postCalculate(env, calculateBody(t, "3 * 3"), nil)
	wantJSONBody(t, hit, `{"expression":"3 * 3","result":9,"cached":true}`)
}

// TestCalculateValidationPrecedesCache pre-seeds entries under strings that fail
// lexical/syntax validation and under request-level invalid cases. Validation
// and body checks must run before any cache lookup, so none of the sentinels may
// be served (or removed); only a genuinely valid expression is a hit.
func TestCalculateValidationPrecedesCache(t *testing.T) {
	env := newTestEnv(t, 100, time.Minute)
	longLiteral := strings.Repeat("9", 400)

	sentinels := []struct {
		name     string
		expr     string
		sentinel float64
		wantCode string
	}{
		{name: "invalid character", expr: "2 + @", sentinel: 111, wantCode: "invalid_expression"},
		{name: "invalid operator sequence", expr: "2 + * 3", sentinel: 222, wantCode: "invalid_expression"},
		{name: "empty expression", expr: "", sentinel: 333, wantCode: "invalid_expression"},
		{name: "incomplete sqrt", expr: "sqrt(", sentinel: 444, wantCode: "invalid_expression"},
		{name: "multiple decimal points", expr: "1.2.3", sentinel: 555, wantCode: "invalid_expression"},
		{name: "literal overflow", expr: longLiteral, sentinel: 666, wantCode: "numeric_overflow"},
	}
	for _, s := range sentinels {
		env.cache.Set(s.expr, s.sentinel)
	}
	for _, s := range sentinels {
		t.Run(s.name, func(t *testing.T) {
			rec := postCalculate(env, calculateBody(t, s.expr), nil)
			decodeErrorCode(t, rec, http.StatusBadRequest, s.wantCode)
			assertErrorHasNoCachedField(t, rec)
			if got, ok := env.cache.Get(s.expr); !ok || got != s.sentinel {
				t.Errorf("seeded cache entry for invalid expression changed: got (%v, %v), want (%v, true)", got, ok, s.sentinel)
			}
		})
	}

	// Request validation precedes the cache too: a missing expression is 400 even
	// though the empty-expression key is seeded, and malformed JSON never looks
	// anything up.
	env.cache.Set("", 777)
	rec := postCalculate(env, `{}`, nil)
	decodeError(t, rec, http.StatusBadRequest, invalidRequestCode, missingExpressionMessage)
	assertErrorHasNoCachedField(t, rec)
	if got, ok := env.cache.Get(""); !ok || got != 777 {
		t.Errorf("empty-expression sentinel after missing-expression request = (%v, %v), want (777, true)", got, ok)
	}

	rec = postCalculate(env, `{"expression":`, nil)
	decodeError(t, rec, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
	assertErrorHasNoCachedField(t, rec)

	// 415 and 413 are decided before the cache as well: a warm entry for
	// "1 + 1" must not be served for a wrong content type or an oversized body.
	env.cache.Set("1 + 1", 5151)
	rec = doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, "1 + 1"), map[string]string{
		"X-API-Key":    testAPIKey,
		"Content-Type": "text/plain",
	})
	decodeError(t, rec, http.StatusUnsupportedMediaType, unsupportedMediaTypeCode, unsupportedMediaTypeMessage)
	assertErrorHasNoCachedField(t, rec)

	oversized := `{"expression":"1 + 1"}` + strings.Repeat(" ", 17*1024)
	rec = postCalculate(env, oversized, nil)
	decodeError(t, rec, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
	assertErrorHasNoCachedField(t, rec)

	hit := postCalculate(env, calculateBody(t, "1 + 1"), nil)
	wantJSONBody(t, hit, `{"expression":"1 + 1","result":5151,"cached":true}`)
}

// TestCalculateAuthAndRateLimitPrecedeCache covers warm-cache ordering: auth and
// per-IP rate limiting run before any cache lookup. Unauthenticated requests are
// 401 (no cached value, no quota), cached hits consume quota, an exhausted
// bucket returns 429 instead of a cached 200, and refill restores the hit.
func TestCalculateAuthAndRateLimitPrecedeCache(t *testing.T) {
	const (
		expr     = "6 * 7"
		sentinel = 999.0
		origin   = "http://localhost:5173"
	)
	env := newTestEnv(t, 2, 2*time.Second)
	env.cache.Set(expr, sentinel)

	// Warm cache does not bypass auth. Rejected requests never see the sentinel
	// and never consume quota.
	for _, key := range []string{"", "wrong-key", strings.ToUpper(testAPIKey)} {
		rec := postCalculate(env, calculateBody(t, expr), map[string]string{"X-API-Key": key})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		assertErrorHasNoCachedField(t, rec)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
			t.Errorf("%s = %q on 401 with key %q, want empty", ratelimit.LimitHeader, got, key)
		}
	}
	rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, calculateBody(t, expr), map[string]string{"Content-Type": "application/json"})
	decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
	if got, ok := env.cache.Get(expr); !ok || got != sentinel {
		t.Errorf("cache after unauthenticated requests = (%v, %v), want (%v, true)", got, ok, sentinel)
	}

	// Valid key: cached hits consume quota (2 allowed per 2s).
	first := postCalculate(env, calculateBody(t, expr), map[string]string{"Origin": origin})
	wantJSONBody(t, first, `{"expression":"6 * 7","result":999,"cached":true}`)
	assertCachedBodyShape(t, first, expr, sentinel, true)
	if got := first.Header().Get(ratelimit.LimitHeader); got != "2" {
		t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "2")
	}
	if got := first.Header().Get(ratelimit.RemainingHeader); got != "1" {
		t.Errorf("%s = %q, want %q", ratelimit.RemainingHeader, got, "1")
	}
	assertCORSAllowed(t, first, origin)
	assertCORSExposes(t, first)

	second := postCalculate(env, calculateBody(t, expr), nil)
	wantJSONBody(t, second, `{"expression":"6 * 7","result":999,"cached":true}`)
	if got := second.Header().Get(ratelimit.RemainingHeader); got != "0" {
		t.Errorf("second hit %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
	}

	// Exhausted bucket: 429, not a cached 200.
	third := postCalculate(env, calculateBody(t, expr), map[string]string{"Origin": origin})
	decodeError(t, third, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	if got := third.Header().Get(ratelimit.RetryAfterHeader); got != "1" {
		t.Errorf("%s = %q, want %q", ratelimit.RetryAfterHeader, got, "1")
	}
	assertErrorHasNoCachedField(t, third)
	assertCORSAllowed(t, third, origin)

	// Auth still runs first while exhausted: a wrong key is 401, not 429.
	bad := postCalculate(env, calculateBody(t, expr), map[string]string{"X-API-Key": "wrong-key"})
	decodeError(t, bad, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")

	// Health remains public, and the cache entry is intact.
	if health := doRequest(env.handler, http.MethodGet, "/healthz", nil); health.Code != http.StatusOK {
		t.Errorf("health while limited: status = %d, want 200", health.Code)
	}
	if got, ok := env.cache.Get(expr); !ok || got != sentinel {
		t.Errorf("cache after 429s = (%v, %v), want (%v, true)", got, ok, sentinel)
	}

	// Refill restores the cached hit.
	env.clock.Advance(2 * time.Second)
	after := postCalculate(env, calculateBody(t, expr), nil)
	wantJSONBody(t, after, `{"expression":"6 * 7","result":999,"cached":true}`)
	if got := after.Header().Get(ratelimit.RemainingHeader); got != "1" {
		t.Errorf("after refill %s = %q, want %q", ratelimit.RemainingHeader, got, "1")
	}
}

// TestCalculateConcurrentWarmCacheHits sends many identical requests to a
// pre-warmed cache from concurrent goroutines. Every request must be a
// cached:true hit with the stored value; the cache does not need single-flight
// for this, only thread-safe reads and consistent logging/quota accounting.
func TestCalculateConcurrentWarmCacheHits(t *testing.T) {
	const (
		expr     = "9 * 9"
		sentinel = 777.0
		requests = 16
	)
	env := newTestEnv(t, 100, time.Minute)
	env.cache.Set(expr, sentinel)
	body := calculateBody(t, expr)

	results := make(chan *httptest.ResponseRecorder, requests)
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- doRequestWithBody(env.handler, http.MethodPost, calculatePath, body, calculateHeaders(nil))
		}()
	}
	wg.Wait()
	close(results)

	count := 0
	for rec := range results {
		count++
		wantJSONBody(t, rec, `{"expression":"9 * 9","result":777,"cached":true}`)
		assertCachedBodyShape(t, rec, expr, sentinel, true)
	}
	if count != requests {
		t.Fatalf("responses = %d, want %d", count, requests)
	}

	// One log entry per request, and neither the API key nor the expression
	// appears in the logs.
	logs := env.logs.String()
	if strings.Contains(logs, testAPIKey) {
		t.Error("concurrent cache-hit logs contain the API key")
	}
	if strings.Contains(logs, expr) {
		t.Error("concurrent cache-hit logs contain the request expression")
	}
	if entries := decodeLogEntries(t, env.logs.Bytes()); len(entries) != requests {
		t.Errorf("log entries = %d, want %d", len(entries), requests)
	}
	if got, ok := env.cache.Get(expr); !ok || got != sentinel {
		t.Errorf("cache after concurrent hits = (%v, %v), want (%v, true)", got, ok, sentinel)
	}
}

// TestWriteCalculatorErrorUnexpectedError covers the defensive 500 branch of
// writeCalculatorError directly. The calculator engine returns only
// *calculator.Error for client input, so this branch is unreachable through
// HTTP; calling the unexported mapping helper with a generic error pins the
// fallback without adding an injectable production seam. The client must see the
// standard 500 envelope with no cached field and no internal detail, while the
// log records the stage and the underlying error for operators.
func TestWriteCalculatorErrorUnexpectedError(t *testing.T) {
	tests := []struct {
		name  string
		stage string
	}{
		{name: "compile stage", stage: "compile"},
		{name: "evaluation stage", stage: "evaluation"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			rec := httptest.NewRecorder()
			const internalDetail = "unexpected engine failure: internal canary 7c2d"

			writeCalculatorError(rec, logger, errors.New(internalDetail), tt.stage)

			decodeError(t, rec, http.StatusInternalServerError, internalErrorCode, internalErrorMessage)
			assertErrorHasNoCachedField(t, rec)
			for _, leak := range []string{internalDetail, "internal canary", testAPIKey, "expression"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Errorf("response leaked %q: %s", leak, rec.Body.String())
				}
			}

			entries := decodeLogEntries(t, logs.Bytes())
			if len(entries) != 1 {
				t.Fatalf("log entries = %d, want 1", len(entries))
			}
			entry := entries[0]
			if got, want := entry["msg"], "calculate: unexpected "+tt.stage+" error"; got != want {
				t.Errorf("log msg = %v, want %q", got, want)
			}
			if entry["error"] != internalDetail {
				t.Errorf("log error = %v, want the internal error for operators", entry["error"])
			}
			for key := range entry {
				switch key {
				case "time", "level", "msg", "error":
				default:
					t.Errorf("unexpected log field %q (must not log expressions or request data)", key)
				}
			}
			if strings.Contains(logs.String(), testAPIKey) {
				t.Errorf("logs contain the API key: %s", logs.String())
			}
		})
	}
}

// TestRequestOrderingUnderRateLimit pins the request pipeline order for
// malformed/unacceptable requests:
//
//	auth -> rate limit -> Content-Type -> body/JSON -> Compile -> cache -> Evaluate
//
// Auth failures consume no quota; content-type and body rejections occur after
// the limiter and consume one token (an omitted Content-Type is accepted, while
// an explicitly wrong one returns 415). An exhausted bucket is rejected with
// 429 before the body is parsed or a content type is examined.
// Compilation-before-cache and cache-before-evaluation are pinned by
// TestCalculateValidationPrecedesCache and
// TestCalculateAuthAndRateLimitPrecedeCache.
func TestRequestOrderingUnderRateLimit(t *testing.T) {
	const malformedBody = `{"expression":`

	t.Run("malformed JSON spends quota before validation fails", func(t *testing.T) {
		env := newTestEnv(t, 1, time.Minute)

		rec := postCalculate(env, malformedBody, nil)
		decodeError(t, rec, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "1" {
			t.Errorf("%s = %q, want %q", ratelimit.LimitHeader, got, "1")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("%s = %q, want %q (malformed request spent the token)", ratelimit.RemainingHeader, got, "0")
		}

		// The token is gone: a valid request from the same client is limited,
		// with a full minute until the single token refills.
		rec = postCalculate(env, calculateBody(t, "1 + 1"), nil)
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
		if got := rec.Header().Get(ratelimit.LimitHeader); got != "1" {
			t.Errorf("429 %s = %q, want %q", ratelimit.LimitHeader, got, "1")
		}
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("429 %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
		}
		if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "60" {
			t.Errorf("429 %s = %q, want %q", ratelimit.RetryAfterHeader, got, "60")
		}
	})

	t.Run("unsupported content type also spends quota before rejection", func(t *testing.T) {
		env := newTestEnv(t, 1, time.Minute)

		rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, malformedBody, map[string]string{
			"X-API-Key":    testAPIKey,
			"Content-Type": "text/plain",
		})
		decodeError(t, rec, http.StatusUnsupportedMediaType, unsupportedMediaTypeCode, unsupportedMediaTypeMessage)
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("%s = %q, want %q (415 spent the token)", ratelimit.RemainingHeader, got, "0")
		}

		rec = postCalculate(env, calculateBody(t, "1 + 1"), nil)
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	})

	t.Run("authentication failures consume no quota and precede validation", func(t *testing.T) {
		env := newTestEnv(t, 1, time.Minute)

		rejected := []struct {
			name    string
			headers map[string]string
		}{
			{name: "missing key", headers: map[string]string{"Content-Type": "application/json"}},
			{name: "wrong key", headers: map[string]string{"Content-Type": "application/json", "X-API-Key": "wrong-key"}},
			{name: "wrong-case key", headers: map[string]string{"Content-Type": "application/json", "X-API-Key": strings.ToUpper(testAPIKey)}},
		}
		for _, tt := range rejected {
			rec := doRequestWithBody(env.handler, http.MethodPost, calculatePath, malformedBody, tt.headers)
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s: %s = %q on 401, want empty", tt.name, ratelimit.LimitHeader, got)
			}
		}

		// No quota was consumed by the 401s: a valid key reaches body validation
		// and spends the token there.
		rec := postCalculate(env, malformedBody, nil)
		decodeError(t, rec, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
		if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
			t.Errorf("after auth failures: %s = %q, want %q", ratelimit.RemainingHeader, got, "0")
		}
		rec = postCalculate(env, calculateBody(t, "1 + 1"), nil)
		decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
	})

	t.Run("exhausted bucket rejects malformed request with 429 before parsing", func(t *testing.T) {
		env := newTestEnv(t, 1, time.Minute)

		// Spend the single token with a valid request.
		rec := doRequest(env.handler, http.MethodGet, "/api/v1/ping", map[string]string{"X-API-Key": testAPIKey})
		if rec.Code != http.StatusOK {
			t.Fatalf("priming ping: status = %d, want 200", rec.Code)
		}

		// Malformed JSON gets 429, not 400: body parsing is behind the limiter.
		for _, name := range []string{"malformed JSON", "valid JSON"} {
			body := malformedBody
			if name == "valid JSON" {
				body = calculateBody(t, "1 + 1")
			}
			rec = postCalculate(env, body, nil)
			decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
			if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != "60" {
				t.Errorf("%s: 429 %s = %q, want %q", name, ratelimit.RetryAfterHeader, got, "60")
			}
		}

		// Auth still runs before the limiter: wrong/missing keys get 401, not 429.
		rec = postCalculate(env, malformedBody, map[string]string{"X-API-Key": "wrong-key"})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
		rec = doRequestWithBody(env.handler, http.MethodPost, calculatePath, malformedBody, map[string]string{"Content-Type": "application/json"})
		decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")

		// The public health endpoint remains available while the client is limited.
		if health := doRequest(env.handler, http.MethodGet, "/healthz", nil); health.Code != http.StatusOK {
			t.Errorf("health while limited: status = %d, want 200", health.Code)
		}
	})
}
