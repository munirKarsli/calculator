package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
	"github.com/munirkarsli/calculator/backend/internal/resultcache"
)

const fuzzConfiguredAPIKey = "fuzz-configured-api-key-do-not-leak-7f3a"

// FuzzCalculateHandler feeds arbitrary request bodies and Content-Type values
// through the full router (auth, rate limiting, validation, compile, cache,
// evaluation, JSON encoding, logging, and panic recovery) twice per input.
//
// A fresh router with an empty cache is created for each input, so the two
// identical requests are deterministic and independent of previous inputs:
//
//   - The handler never panics and never returns 5xx: only 200, 400, 413, and
//     415 are permitted (a recovered panic would surface as 500 and fail).
//   - Every response is JSON with a consistent envelope. A 200 has exactly
//     expression, result, and cached; an error has exactly error{code,message}
//     and no cached field. Status/code mapping is checked.
//   - A first-request success reports cached:false and is stored, so the
//     identical second request is a cached:true hit with the same expression
//     and result. A first-request error is identical on repeat and never becomes
//     a cached success.
//   - No response body/header and no log line contains the configured API key;
//     logs carry only the fixed request fields, never headers or bodies, so the
//     expression cannot leak into logs.
//
// Seeds cover valid expressions (including -0 and errors), malformed and
// wrong-type JSON, unknown/duplicate/trailing fields, invalid UTF-8 and
// surrogate escapes, oversized and deeply nested bodies, and accepted and
// rejected Content-Type values.
func FuzzCalculateHandler(f *testing.F) {
	oversized := `{"expression":"` + strings.Repeat("1+", 9000) + `1"}`
	deepValue := `{"expression":` + strings.Repeat("[", 7000) + strings.Repeat("]", 7000) + `}`
	seeds := []struct {
		body        string
		contentType string
	}{
		{`{"expression":"2 + 2"}`, "application/json"},
		{`{"expression":"(5 + 3) * (10 - 2) / 4"}`, "application/json"},
		{`{"expression":"-0"}`, "application/json"},
		{`{"expression":"sqrt(16)"}`, "application/json"},
		{`{"expression":"1 / 0"}`, "application/json"},
		{`{"expression":"sqrt(-4)"}`, "application/json"},
		{`{"expression":"10 ^ 309"}`, "application/json"},
		{`{"expression":"2 + @"}`, "application/json"},
		{`{"expression":""}`, "application/json"},
		{`{}`, "application/json"},
		{`{"expression":null}`, "application/json"},
		{`{"expression":42}`, "application/json"},
		{`{"expression":true}`, "application/json"},
		{`{"expression":["1+1"]}`, "application/json"},
		{`null`, "application/json"},
		{`[]`, "application/json"},
		{`"2 + 2"`, "application/json"},
		{`{"expression":`, "application/json"},
		{`{"expression":"1 + 1","extra":true}`, "application/json"},
		{`{"expression":"1 + 1"}{"expression":"2 + 2"}`, "application/json"},
		{`{"expression":"1 + 1"} trailing`, "application/json"},
		{`{"expression":"1 + 1","expression":"2 + 2"}`, "application/json"},
		{`{"expression":"1 + 1","expression":42}`, "application/json"},
		{`{"expression":42,"expression":"2 + 2"}`, "application/json"},
		{"", "application/json"},
		{"  \n\t ", "application/json"},
		{"{\"expression\":\"1 \xff 1\"}", "application/json"},
		{"{\"expression\":\"1 \\u0000 2\"}", "application/json"},
		{`{"expression":"\ud800"}`, "application/json"},
		{`{"expression":"\ud83d\ude00"}`, "application/json"},
		{oversized, "application/json"},
		{`{"expression":` + strings.Repeat("9", 17000) + `}`, "application/json"},
		{deepValue, "application/json"},
		{`{"expression":"3 + 3"}`, ""},
		{`{"expression":"3 + 3"}`, "application/json; charset=utf-8"},
		{`{"expression":"3 + 3"}`, "Application/JSON"},
		{`{"expression":"3 + 3"}`, "text/plain"},
		{`{"expression":"3 + 3"}`, "application/ld+json"},
		{`{"expression":"3 + 3"}`, "application/json; charset"},
	}
	for _, seed := range seeds {
		f.Add(seed.body, seed.contentType)
	}

	allowedStatuses := map[int]bool{
		http.StatusOK:                    true,
		http.StatusBadRequest:            true,
		http.StatusRequestEntityTooLarge: true,
		http.StatusUnsupportedMediaType:  true,
	}
	allowedErrorCodes := map[string]bool{
		"invalid_request":        true,
		"invalid_expression":     true,
		"division_by_zero":       true,
		"domain_error":           true,
		"numeric_overflow":       true,
		payloadTooLargeCode:      true,
		unsupportedMediaTypeCode: true,
	}
	allowedLogFields := map[string]bool{
		"time": true, "level": true, "msg": true,
		"method": true, "path": true, "status": true, "bytes": true,
		"duration_ms": true, "request_id": true, "remote_addr": true,
	}

	f.Fuzz(func(t *testing.T, body, contentType string) {
		var logs bytes.Buffer
		logger := slog.New(slog.NewJSONHandler(&logs, nil))
		router := NewRouter(Options{
			APIKey:         fuzzConfiguredAPIKey,
			Limiter:        ratelimit.New(1_000_000, time.Hour),
			Cache:          resultcache.New(resultcache.DefaultTTL),
			AllowedOrigins: []string{"http://localhost:5173"},
			Logger:         logger,
		})

		serve := func() *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodPost, calculatePath, strings.NewReader(body))
			req.RemoteAddr = "198.51.100.200:4000"
			req.Header.Set("X-API-Key", fuzzConfiguredAPIKey)
			if contentType != "" {
				req.Header.Set("Content-Type", contentType)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			return rec
		}

		first := serve()
		second := serve()

		// Shared response invariants.
		for i, rec := range []*httptest.ResponseRecorder{first, second} {
			if !allowedStatuses[rec.Code] {
				t.Fatalf("request %d: status = %d, want one of 200/400/413/415; body = %s", i+1, rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
				t.Errorf("request %d: Content-Type = %q, want %q", i+1, got, httpjson.ContentType)
			}
			if got := rec.Header().Get("X-API-Key"); got != "" {
				t.Errorf("request %d: response includes X-API-Key header %q", i+1, got)
			}
			if got := rec.Header().Get("Set-Cookie"); got != "" {
				t.Errorf("request %d: response sets cookie %q", i+1, got)
			}
			for name, values := range rec.Header() {
				for _, value := range values {
					if strings.Contains(value, fuzzConfiguredAPIKey) {
						t.Errorf("request %d: header %s exposes the API key", i+1, name)
					}
				}
			}
			if strings.Contains(rec.Body.String(), fuzzConfiguredAPIKey) {
				t.Errorf("request %d: body exposes the API key: %s", i+1, rec.Body.String())
			}
		}

		checkSuccess := func(rec *httptest.ResponseRecorder) (string, float64, bool) {
			t.Helper()
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatalf("decode success body: %v; body = %s", err, rec.Body.String())
			}
			if len(raw) != 3 {
				t.Fatalf("success fields = %v, want exactly expression, result, cached", raw)
			}
			for _, key := range []string{"expression", "result", "cached"} {
				if _, ok := raw[key]; !ok {
					t.Fatalf("success response missing %q; body = %s", key, rec.Body.String())
				}
			}
			var got struct {
				Expression *string  `json:"expression"`
				Result     *float64 `json:"result"`
				Cached     *bool    `json:"cached"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode success values: %v; body = %s", err, rec.Body.String())
			}
			if got.Expression == nil || got.Result == nil || got.Cached == nil {
				t.Fatalf("success response has wrong value types; body = %s", rec.Body.String())
			}
			if math.IsNaN(*got.Result) || math.IsInf(*got.Result, 0) {
				t.Fatalf("success result = %v, want finite", *got.Result)
			}
			return *got.Expression, *got.Result, *got.Cached
		}

		checkError := func(rec *httptest.ResponseRecorder) (string, string) {
			t.Helper()
			var top map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &top); err != nil {
				t.Fatalf("decode error body: %v; body = %s", err, rec.Body.String())
			}
			if len(top) != 1 {
				t.Fatalf("error fields = %v, want only error", top)
			}
			rawError, ok := top["error"]
			if !ok {
				t.Fatalf("missing error field; body = %s", rec.Body.String())
			}
			var detail map[string]string
			if err := json.Unmarshal(rawError, &detail); err != nil {
				t.Fatalf("decode error object: %v; body = %s", err, rec.Body.String())
			}
			if len(detail) != 2 || detail["code"] == "" || detail["message"] == "" {
				t.Fatalf("error object = %v, want exactly non-empty code and message", detail)
			}
			return detail["code"], detail["message"]
		}

		if first.Code == http.StatusOK {
			if second.Code != http.StatusOK {
				t.Fatalf("second identical request: status = %d, want 200 (first was 200); body = %s", second.Code, second.Body.String())
			}
			expr1, result1, cached1 := checkSuccess(first)
			expr2, result2, cached2 := checkSuccess(second)
			if cached1 {
				t.Errorf("first request to a fresh cache reported cached:true; body = %s", first.Body.String())
			}
			if !cached2 {
				t.Errorf("second identical request reported cached:false, want a cache hit; body = %s", second.Body.String())
			}
			if expr1 != expr2 || result1 != result2 {
				t.Errorf("hit mismatch: first=(%q, %v) second=(%q, %v)", expr1, result1, expr2, result2)
			}
			if math.Signbit(result1) && result1 == 0 {
				t.Errorf("result = -0, want normalized +0; body = %s", first.Body.String())
			}
		} else {
			code1, message1 := checkError(first)
			code2, message2 := checkError(second)
			if second.Code != first.Code || code2 != code1 || message2 != message1 {
				t.Errorf("error changed on repeat: first=(%d,%q,%q) second=(%d,%q,%q)", first.Code, code1, message1, second.Code, code2, message2)
			}
			if first.Body.String() != second.Body.String() {
				t.Errorf("error body changed on repeat:\nfirst:  %s\nsecond: %s", first.Body.String(), second.Body.String())
			}
			if !allowedErrorCodes[code1] {
				t.Errorf("unexpected error code %q on %d: %s", code1, first.Code, first.Body.String())
			}
			switch first.Code {
			case http.StatusRequestEntityTooLarge:
				if code1 != payloadTooLargeCode {
					t.Errorf("413 code = %q, want %q", code1, payloadTooLargeCode)
				}
			case http.StatusUnsupportedMediaType:
				if code1 != unsupportedMediaTypeCode {
					t.Errorf("415 code = %q, want %q", code1, unsupportedMediaTypeCode)
				}
			case http.StatusBadRequest:
				if code1 == payloadTooLargeCode || code1 == unsupportedMediaTypeCode {
					t.Errorf("400 carried a non-400 code %q", code1)
				}
			}
		}

		// Log safety and accounting: exactly one line per request, fixed fields
		// only, matching statuses, and no key material.
		entries := decodeLogEntries(t, logs.Bytes())
		if len(entries) != 2 {
			t.Fatalf("log entries = %d, want 2 (one per request): %s", len(entries), logs.String())
		}
		for i, entry := range entries {
			if entry["msg"] != "http request" {
				t.Errorf("log entry %d: msg = %v, want http request (no panic/error logs expected)", i, entry["msg"])
			}
			for key := range entry {
				if !allowedLogFields[key] {
					t.Errorf("log entry %d: unexpected field %q (expression/body/header leak)", i, key)
				}
			}
			if entry["method"] != http.MethodPost || entry["path"] != calculatePath {
				t.Errorf("log entry %d: method/path = %v %v, want POST %s", i, entry["method"], entry["path"], calculatePath)
			}
			status, ok := entry["status"].(float64)
			if !ok {
				t.Fatalf("log entry %d: status = %v, want number", i, entry["status"])
			}
			wantStatus := first.Code
			if i == 1 {
				wantStatus = second.Code
			}
			if int(status) != wantStatus {
				t.Errorf("log entry %d: status = %v, want %d", i, status, wantStatus)
			}
		}
		logText := logs.String()
		for _, forbidden := range []string{fuzzConfiguredAPIKey, "X-API-Key", "api_key"} {
			if strings.Contains(logText, forbidden) {
				t.Errorf("logs contain %q: %s", forbidden, logText)
			}
		}
	})
}
