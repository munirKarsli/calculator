// Package httpjson provides shared helpers for writing JSON responses and
// the consistent JSON error envelope used by the API.
package httpjson

import (
	"encoding/json"
	"net/http"
)

// ContentType is the media type of every JSON response.
const ContentType = "application/json"

// Error is the machine-readable error payload nested in an error envelope.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorEnvelope is the response body for every API error:
//
//	{"error":{"code":"<code>","message":"<message>"}}
type ErrorEnvelope struct {
	Error Error `json:"error"`
}

// fallbackErrorBody is written if a payload cannot be encoded. It matches the
// standard 500 error envelope and never leaks encoding details.
const fallbackErrorBody = `{"error":{"code":"internal_error","message":"Internal server error"}}`

// Write writes v as a JSON response with the given status code.
func Write(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		// Callers only pass our own response types, so this should be
		// unreachable; fail safe without exposing the encoding error.
		writeRaw(w, http.StatusInternalServerError, []byte(fallbackErrorBody))
		return
	}
	writeRaw(w, status, body)
}

// WriteError writes the standard error envelope with the given status, code,
// and message.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	Write(w, status, ErrorEnvelope{Error: Error{Code: code, Message: message}})
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	h := w.Header()
	h.Set("Content-Type", ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
