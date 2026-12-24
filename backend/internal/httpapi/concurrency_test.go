package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

// TestMixedConcurrentHTTPRequests exercises the whole request path with a mixed
// workload running at the same time: authentication failures, quota exhaustion,
// cache hits and misses, valid and invalid calculations, malformed JSON, CORS,
// and multiple client IPs (including IPv6).
//
// Determinism under concurrency comes from partitioning clients:
//   - IP A sends 30 valid-key requests against a 20-request bucket, so exactly 20
//     pass the limiter and exactly 10 are 429. Every non-429 request must match
//     its own expected outcome; each uses a unique expression or a pre-warmed key,
//     so results and cached flags do not depend on scheduling order.
//   - IP B sends 12 valid-key requests (all within its 20-request bucket), each
//     with a unique expression or the pre-warmed key.
//   - IP C sends 8 authentication failures (which must not consume quota), then
//     one valid warm-cache request that must observe a full bucket.
//   - IP D is IPv6 and must have its own independent bucket.
//
// Everything is asserted after the concurrent phase, in the test goroutine:
// per-request status/body/headers, aggregate quota counts, cache state, and the
// request log.
func TestMixedConcurrentHTTPRequests(t *testing.T) {
	const (
		limit       = 20
		interval    = time.Minute // 20 tokens/min => one token per 3s
		origin      = "http://localhost:5173"
		warmExpr    = "6 * 7"
		warmResult  = 42.0
		clientA     = "198.51.100.10:4000"
		clientB     = "198.51.100.11:4001"
		clientC     = "198.51.100.12:4002"
		clientIPv6  = "[2001:db8::5]:443"
		limitValue  = "20"
		retryAfter  = "3"
		wrongKey    = "wrong-mixed-key"
		wrongCased  = "TEST-API-KEY"
		unknownJSON = `{"expression":"1 + 1","extra":true}`
	)

	env := newTestEnv(t, limit, interval)
	env.cache.Set(warmExpr, warmResult)

	auth := map[string]string{"X-API-Key": testAPIKey}
	corsAuth := map[string]string{"X-API-Key": testAPIKey, "Origin": origin}
	jsonType := map[string]string{"Content-Type": "application/json"}

	type job struct {
		name           string
		ip             string
		method         string
		path           string
		body           string
		headers        map[string]string
		limited        bool // may be 429 because it belongs to the exhausted IP A bucket
		wantStatus     int  // expected status when not 429
		wantCode       string
		wantMessage    string
		wantExpression string
		wantResult     float64
		wantCached     bool
		wantCORS       bool
	}

	var jobs []job
	add := func(j job) { jobs = append(jobs, j) }

	// ---- IP A: 30 valid-key requests -> exactly 20 allowed, 10 rate limited ----
	// Six cache hits on the pre-warmed expression (still consuming quota).
	for i := 0; i < 6; i++ {
		headers := auth
		wantCORS := false
		if i == 0 {
			headers = corsAuth
			wantCORS = true
		}
		add(job{
			name: fmt.Sprintf("A warm cache hit %d", i), ip: clientA,
			method: http.MethodPost, path: calculatePath, body: calculateBody(t, warmExpr),
			headers: calculateHeaders(headers), limited: true, wantStatus: http.StatusOK,
			wantExpression: warmExpr, wantResult: warmResult, wantCached: true, wantCORS: wantCORS,
		})
	}
	// Four ping requests cover the other protected route.
	for i := 0; i < 4; i++ {
		headers := auth
		wantCORS := false
		if i == 0 {
			headers = corsAuth
			wantCORS = true
		}
		add(job{
			name: fmt.Sprintf("A ping %d", i), ip: clientA,
			method: http.MethodGet, path: "/api/v1/ping",
			headers: headers, limited: true, wantStatus: http.StatusOK,
			wantCORS: wantCORS,
		})
	}
	for i := 0; i < 14; i++ {
		expr := fmt.Sprintf("%d + 1", 1000+i)
		want := float64(1001 + i)
		headers := auth
		wantCORS := false
		if i%5 == 0 {
			headers = corsAuth
			wantCORS = true
		}
		add(job{
			name: fmt.Sprintf("A cold miss %d", i), ip: clientA,
			method: http.MethodPost, path: calculatePath, body: calculateBody(t, expr),
			headers: calculateHeaders(headers), limited: true, wantStatus: http.StatusOK,
			wantExpression: expr, wantResult: want, wantCached: false, wantCORS: wantCORS,
		})
	}
	// Six A error requests (they still consume quota before validation/evaluation).
	for _, errJob := range []struct {
		name, body, code, message string
	}{
		{"A invalid syntax", calculateBody(t, "2 + * 3"), "invalid_expression", "Unexpected token '*' at position 5"},
		{"A bad number", calculateBody(t, "1.2.3"), "invalid_expression", "Invalid number: multiple decimal points at position 4"},
		{"A incomplete sqrt", calculateBody(t, "sqrt("), "invalid_expression", "Unexpected end of expression at position 6"},
		{"A division by zero", calculateBody(t, "1 / 0"), "division_by_zero", "Division by zero at position 3"},
		{"A malformed JSON", `{"expression":`, invalidRequestCode, invalidRequestBodyMessage},
		{"A unknown field", unknownJSON, invalidRequestCode, invalidRequestBodyMessage},
	} {
		add(job{
			name: errJob.name, ip: clientA,
			method: http.MethodPost, path: calculatePath, body: errJob.body,
			headers: calculateHeaders(auth), limited: true, wantStatus: http.StatusBadRequest,
			wantCode: errJob.code, wantMessage: errJob.message,
		})
	}

	// ---- IP B: 12 valid-key requests, all within its bucket ----
	// Four warm-cache hits; because this IP is never limited, every one of them
	// is a deterministic cached:true hit.
	for i := 0; i < 4; i++ {
		headers := auth
		wantCORS := false
		if i == 0 {
			headers = corsAuth
			wantCORS = true
		}
		add(job{
			name: fmt.Sprintf("B warm cache hit %d", i), ip: clientB,
			method: http.MethodPost, path: calculatePath, body: calculateBody(t, warmExpr),
			headers: calculateHeaders(headers), wantStatus: http.StatusOK,
			wantExpression: warmExpr, wantResult: warmResult, wantCached: true, wantCORS: wantCORS,
		})
	}
	// Four cold misses with unique expressions are always evaluated (cached:false).
	for i := 0; i < 4; i++ {
		expr := fmt.Sprintf("%d + 2", 2000+i)
		want := float64(2002 + i)
		add(job{
			name: fmt.Sprintf("B cold miss %d", i), ip: clientB,
			method: http.MethodPost, path: calculatePath, body: calculateBody(t, expr),
			headers: calculateHeaders(auth), wantStatus: http.StatusOK,
			wantExpression: expr, wantResult: want, wantCached: false,
		})
	}
	for _, errJob := range []struct {
		name, body, code, message string
	}{
		{"B invalid character", calculateBody(t, "2 + @"), "invalid_expression", "Invalid character '@' at position 5"},
		{"B division by zero", calculateBody(t, "1 / 0"), "division_by_zero", "Division by zero at position 3"},
		{"B domain error", calculateBody(t, "sqrt(-4)"), "domain_error", "Square root of a negative number at position 1"},
		{"B overflow", calculateBody(t, "10 ^ 309"), "numeric_overflow", "Numeric overflow at position 4"},
	} {
		add(job{
			name: errJob.name, ip: clientB,
			method: http.MethodPost, path: calculatePath, body: errJob.body,
			headers: calculateHeaders(auth), wantStatus: http.StatusBadRequest,
			wantCode: errJob.code, wantMessage: errJob.message,
		})
	}

	// ---- IP C: 8 auth failures (no quota, no cache/validation/method side effects) ----
	authFailures := []job{
		{name: "C missing key ping", ip: clientC, method: http.MethodGet, path: "/api/v1/ping"},
		{name: "C wrong key ping", ip: clientC, method: http.MethodGet, path: "/api/v1/ping", headers: map[string]string{"X-API-Key": wrongKey}},
		{name: "C empty key ping", ip: clientC, method: http.MethodGet, path: "/api/v1/ping", headers: map[string]string{"X-API-Key": ""}},
		{name: "C wrong-case key ping with CORS", ip: clientC, method: http.MethodGet, path: "/api/v1/ping", headers: map[string]string{"X-API-Key": wrongCased, "Origin": origin}, wantCORS: true},
		{name: "C missing key valid calculate with CORS", ip: clientC, method: http.MethodPost, path: calculatePath, body: calculateBody(t, warmExpr), headers: map[string]string{"Content-Type": "application/json", "Origin": origin}, wantCORS: true},
		{name: "C wrong key malformed JSON", ip: clientC, method: http.MethodPost, path: calculatePath, body: `{"expression":`, headers: map[string]string{"Content-Type": "application/json", "X-API-Key": wrongKey}},
		{name: "C wrong-case key error expression", ip: clientC, method: http.MethodPost, path: calculatePath, body: calculateBody(t, "1 / 0"), headers: map[string]string{"Content-Type": "application/json", "X-API-Key": wrongCased}},
		{name: "C missing key wrong method", ip: clientC, method: http.MethodPost, path: "/api/v1/ping", headers: jsonType},
	}
	for i := range authFailures {
		authFailures[i].wantStatus = http.StatusUnauthorized
		add(authFailures[i])
	}

	// ---- IP D: IPv6 client with its own bucket ----
	add(job{
		name: "D IPv6 ping", ip: clientIPv6, method: http.MethodGet, path: "/api/v1/ping",
		headers: corsAuth, wantStatus: http.StatusOK, wantCORS: true,
	})
	add(job{
		name: "D IPv6 cold miss", ip: clientIPv6, method: http.MethodPost, path: calculatePath,
		body: calculateBody(t, "3000 + 3"), headers: calculateHeaders(auth), wantStatus: http.StatusOK,
		wantExpression: "3000 + 3", wantResult: 3003, wantCached: false,
	})

	aTotal := 0
	for _, j := range jobs {
		if j.limited {
			aTotal++
		}
	}
	if aTotal != 30 {
		t.Fatalf("IP A jobs = %d, want 30", aTotal)
	}

	// ---- Run all jobs concurrently ----
	type jobResult struct {
		job     job
		rec     *httptest.ResponseRecorder
		allowed bool
	}
	results := make([]jobResult, len(jobs))
	var wg sync.WaitGroup
	for i := range jobs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			j := jobs[i]
			var rec *httptest.ResponseRecorder
			if j.body == "" {
				rec = doRequestFrom(env.handler, j.method, j.path, j.ip, j.headers)
			} else {
				rec = doRequestWithBodyFrom(env.handler, j.method, j.path, j.ip, j.body, j.headers)
			}
			results[i] = jobResult{job: j, rec: rec}
		}(i)
	}
	wg.Wait()

	// ---- Assertions in the test goroutine ----
	statusCounts := make(map[int]int)
	aAllowed, aRateLimited := 0, 0
	for _, result := range results {
		j, rec := result.job, result.rec
		statusCounts[rec.Code]++

		// Common response invariants: JSON envelope, no key material, no
		// credential echo, no cookies, CORS only when an allowed Origin was sent.
		if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
			t.Errorf("%s: Content-Type = %q, want %q", j.name, got, httpjson.ContentType)
		}
		if got := rec.Header().Get("X-API-Key"); got != "" {
			t.Errorf("%s: response includes X-API-Key header %q", j.name, got)
		}
		if got := rec.Header().Get("Set-Cookie"); got != "" {
			t.Errorf("%s: response sets cookie %q", j.name, got)
		}
		for name, values := range rec.Header() {
			for _, value := range values {
				for _, secret := range []string{testAPIKey, wrongKey, wrongCased} {
					if strings.Contains(value, secret) {
						t.Errorf("%s: header %s exposes key material", j.name, name)
					}
				}
			}
		}
		for _, secret := range []string{testAPIKey, wrongKey, wrongCased} {
			if strings.Contains(rec.Body.String(), secret) {
				t.Errorf("%s: body exposes key material: %s", j.name, rec.Body.String())
			}
		}
		if j.wantCORS {
			assertCORSAllowed(t, rec, origin)
			assertCORSExposes(t, rec)
		} else {
			assertNoCORSHeaders(t, rec)
		}

		// Rate-limited requests: only IP A may be rate limited, exactly 10 of its
		// 30 valid-key requests.
		if rec.Code == http.StatusTooManyRequests {
			if !j.limited {
				t.Errorf("%s: unexpected 429 (not part of the exhausted bucket)", j.name)
				continue
			}
			aRateLimited++
			decodeError(t, rec, http.StatusTooManyRequests, "rate_limit_exceeded", "Rate limit exceeded. Try again later.")
			assertErrorHasNoCachedField(t, rec)
			if got := rec.Header().Get(ratelimit.LimitHeader); got != limitValue {
				t.Errorf("%s: 429 %s = %q, want %q", j.name, ratelimit.LimitHeader, got, limitValue)
			}
			if got := rec.Header().Get(ratelimit.RemainingHeader); got != "0" {
				t.Errorf("%s: 429 %s = %q, want 0", j.name, ratelimit.RemainingHeader, got)
			}
			if got := rec.Header().Get(ratelimit.RetryAfterHeader); got != retryAfter {
				t.Errorf("%s: 429 %s = %q, want %q", j.name, ratelimit.RetryAfterHeader, got, retryAfter)
			}
			continue
		}

		if j.limited {
			aAllowed++
		}
		if rec.Code != j.wantStatus {
			t.Errorf("%s: status = %d, want %d; body = %s", j.name, rec.Code, j.wantStatus, rec.Body.String())
			continue
		}

		switch j.wantStatus {
		case http.StatusOK:
			// All 200s in this test are either ping pong or calculate results.
			if j.path == "/api/v1/ping" {
				wantJSONBody(t, rec, `{"message":"pong"}`)
			} else {
				body := rec.Body.String()
				wantBody := fmt.Sprintf(`{"expression":%q,"result":%v,"cached":%t}`, j.wantExpression, j.wantResult, j.wantCached)
				if body != wantBody {
					t.Errorf("%s: body = %s, want %s", j.name, body, wantBody)
				}
				assertCachedBodyShape(t, rec, j.wantExpression, j.wantResult, j.wantCached)
			}
			if got := rec.Header().Get(ratelimit.LimitHeader); got != limitValue {
				t.Errorf("%s: %s = %q, want %q", j.name, ratelimit.LimitHeader, got, limitValue)
			}
			remaining, err := strconv.Atoi(rec.Header().Get(ratelimit.RemainingHeader))
			if err != nil || remaining < 0 || remaining >= limit {
				t.Errorf("%s: %s = %q, want in [0, %d)", j.name, ratelimit.RemainingHeader, rec.Header().Get(ratelimit.RemainingHeader), limit)
			}

		case http.StatusBadRequest:
			decodeError(t, rec, http.StatusBadRequest, j.wantCode, j.wantMessage)
			assertErrorHasNoCachedField(t, rec)
			if got := rec.Header().Get(ratelimit.LimitHeader); got != limitValue {
				t.Errorf("%s: %s = %q, want %q", j.name, ratelimit.LimitHeader, got, limitValue)
			}

		case http.StatusUnauthorized:
			decodeError(t, rec, http.StatusUnauthorized, "unauthorized", "Missing or invalid API key")
			assertErrorHasNoCachedField(t, rec)
			if got := rec.Header().Get(ratelimit.LimitHeader); got != "" {
				t.Errorf("%s: 401 %s = %q, want empty", j.name, ratelimit.LimitHeader, got)
			}
			if got := rec.Header().Get(ratelimit.RemainingHeader); got != "" {
				t.Errorf("%s: 401 %s = %q, want empty", j.name, ratelimit.RemainingHeader, got)
			}

		default:
			t.Errorf("%s: unexpected expected status %d", j.name, j.wantStatus)
		}
	}

	if aAllowed != limit || aRateLimited != aTotal-limit {
		t.Errorf("IP A quota outcome: allowed = %d, rate limited = %d, want %d and %d", aAllowed, aRateLimited, limit, aTotal-limit)
	}
	if got := statusCounts[http.StatusUnauthorized]; got != 8 {
		t.Errorf("401 responses = %d, want 8", got)
	}
	for status := range statusCounts {
		if status != http.StatusOK && status != http.StatusBadRequest && status != http.StatusUnauthorized && status != http.StatusTooManyRequests {
			t.Errorf("unexpected status %d in mixed workload", status)
		}
	}

	// ---- IP C follow-up: auth failures consumed no quota and cache is warm ----
	followUp := doRequestWithBodyFrom(env.handler, http.MethodPost, calculatePath, clientC, calculateBody(t, warmExpr), map[string]string{
		"X-API-Key":    testAPIKey,
		"Content-Type": "application/json",
		"Origin":       origin,
	})
	wantJSONBody(t, followUp, `{"expression":"6 * 7","result":42,"cached":true}`)
	assertCachedBodyShape(t, followUp, warmExpr, warmResult, true)
	if got := followUp.Header().Get(ratelimit.RemainingHeader); got != "19" {
		t.Errorf("IP C follow-up %s = %q, want %q (auth failures must not consume quota)", ratelimit.RemainingHeader, got, "19")
	}
	assertCORSAllowed(t, followUp, origin)
	assertCORSExposes(t, followUp)
	statusCounts[http.StatusOK]++

	// ---- Cache state after the mixed workload ----
	for _, tc := range []struct {
		expr string
		want float64
	}{
		{warmExpr, warmResult},
		// IP B and IP D are never rate limited, so their cold expressions were
		// certainly evaluated and stored.
		{"2000 + 2", 2002},
		{"3000 + 3", 3003},
	} {
		if got, ok := env.cache.Get(tc.expr); ok && got != tc.want {
			t.Errorf("cache[%q] = %v, want %v", tc.expr, got, tc.want)
		} else if !ok {
			t.Errorf("cache[%q] missing after mixed workload", tc.expr)
		}
	}
	for _, expr := range []string{"2 + * 3", "1.2.3", "sqrt(", "1 / 0", "2 + @", "sqrt(-4)", "10 ^ 309"} {
		if got, ok := env.cache.Get(expr); ok {
			t.Errorf("error expression %q was cached with value %v", expr, got)
		}
	}

	// ---- Logs: one entry per request (53), expected statuses, no key/expression/body ----
	const totalRequests = 52 + 1 // 30 A + 12 B + 8 C + 2 D + 1 C follow-up
	logOutput := env.logs.String()
	for _, forbidden := range []string{testAPIKey, wrongKey, wrongCased, "6 * 7", "1000 + 1", "3000 + 3", "X-API-Key", "api_key"} {
		if strings.Contains(logOutput, forbidden) {
			t.Errorf("logs contain %q (keys, expressions, headers and bodies must not be logged)", forbidden)
		}
	}
	entries := decodeLogEntries(t, env.logs.Bytes())
	if len(entries) != totalRequests {
		t.Fatalf("log entries = %d, want %d (one per request)", len(entries), totalRequests)
	}
	allowedFields := map[string]bool{
		"time": true, "level": true, "msg": true,
		"method": true, "path": true, "status": true, "bytes": true,
		"duration_ms": true, "request_id": true, "remote_addr": true,
	}
	logStatuses := make(map[int]int)
	for i, entry := range entries {
		if entry["msg"] != "http request" {
			t.Errorf("log entry %d: msg = %v, want http request (no panic entries expected)", i, entry["msg"])
		}
		for key := range entry {
			if !allowedFields[key] {
				t.Errorf("log entry %d: unexpected field %q (possible body/header leak)", i, key)
			}
		}
		status, ok := entry["status"].(float64)
		if !ok {
			t.Fatalf("log entry %d: status = %v, want number", i, entry["status"])
		}
		logStatuses[int(status)]++
		if entry["request_id"] == "" {
			t.Errorf("log entry %d: request_id is empty", i)
		}
	}
	for status, want := range statusCounts {
		if got := logStatuses[status]; got != want {
			t.Errorf("logged status %d count = %d, want %d (response count)", status, got, want)
		}
	}
	if logStatuses[http.StatusTooManyRequests] != 10 || logStatuses[http.StatusUnauthorized] != 8 {
		t.Errorf("logged statuses = %v, want 10x429 and 8x401", logStatuses)
	}
}
