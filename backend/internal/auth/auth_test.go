package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

func TestMiddleware(t *testing.T) {
	const configured = "correct-key"

	tests := []struct {
		name       string
		configured string
		header     string
		setHeader  bool
		wantStatus int
		wantCalled bool
	}{
		{
			name:       "valid key",
			configured: configured,
			header:     "correct-key",
			setHeader:  true,
			wantStatus: http.StatusOK,
			wantCalled: true,
		},
		{
			name:       "missing header",
			configured: configured,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty header",
			configured: configured,
			header:     "",
			setHeader:  true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "wrong key",
			configured: configured,
			header:     "wrong-key",
			setHeader:  true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "prefix of configured key",
			configured: configured,
			header:     "correct",
			setHeader:  true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "configured key with extra suffix",
			configured: configured,
			header:     "correct-key-2",
			setHeader:  true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty configured key fails closed for any header",
			configured: "",
			header:     "anything",
			setHeader:  true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "empty configured key fails closed for empty header",
			configured: "",
			wantStatus: http.StatusUnauthorized,
		},
	}

	unauthorizedBodies := make(map[string]string)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var called bool
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				called = true
				w.WriteHeader(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
			if tt.setHeader {
				req.Header.Set(HeaderName, tt.header)
			}
			rec := httptest.NewRecorder()

			Middleware(tt.configured)(next).ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if called != tt.wantCalled {
				t.Fatalf("next called = %v, want %v", called, tt.wantCalled)
			}

			if tt.wantCalled {
				return
			}

			if got := rec.Header().Get("Content-Type"); got != httpjson.ContentType {
				t.Errorf("Content-Type = %q, want %q", got, httpjson.ContentType)
			}
			var envelope httpjson.ErrorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode error envelope: %v; body = %s", err, rec.Body.String())
			}
			if envelope.Error.Code != UnauthorizedCode || envelope.Error.Message != UnauthorizedMessage {
				t.Errorf("error = %+v, want code %q message %q", envelope.Error, UnauthorizedCode, UnauthorizedMessage)
			}
			unauthorizedBodies[tt.name] = rec.Body.String()
		})
	}

	// Missing and wrong keys must be indistinguishable to a client.
	if missing, wrong := unauthorizedBodies["missing header"], unauthorizedBodies["wrong key"]; missing != wrong {
		t.Errorf("401 body differs between missing and wrong key:\nmissing: %s\nwrong:   %s", missing, wrong)
	}
	if empty, wrong := unauthorizedBodies["empty header"], unauthorizedBodies["wrong key"]; empty != wrong {
		t.Errorf("401 body differs between empty and wrong key:\nempty: %s\nwrong: %s", empty, wrong)
	}
}

// TestMiddlewareHeaderCasing documents that header names are case-insensitive
// at the HTTP layer (net/http canonicalizes wire header names, and Header.Set
// canonicalizes too), while key values are compared byte-for-byte and remain
// case-sensitive.
func TestMiddlewareHeaderCasing(t *testing.T) {
	const configured = "correct-key"
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for _, name := range []string{"x-api-key", "X-Api-Key", "X-API-KEY"} {
		t.Run("header name "+name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
			req.Header.Set(name, configured)
			rec := httptest.NewRecorder()
			Middleware(configured)(next).ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want 200", rec.Code)
			}
		})
	}

	t.Run("key value is case-sensitive", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/ping", nil)
		req.Header.Set(HeaderName, "Correct-Key")
		rec := httptest.NewRecorder()
		Middleware(configured)(next).ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})
}
