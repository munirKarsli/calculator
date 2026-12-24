package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/munirkarsli/calculator/backend/internal/calculator"
	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// Request limits and request/response error details for POST /api/v1/calculate.
const (
	// maxCalculateBodyBytes caps the request body so a single expression cannot
	// consume unbounded memory or CPU. It is deliberately generous for
	// hand-written expressions while keeping the endpoint cheap to protect.
	maxCalculateBodyBytes = 16 << 10 // 16 KiB

	invalidRequestCode       = "invalid_request"
	unsupportedMediaTypeCode = "unsupported_media_type"
	payloadTooLargeCode      = "payload_too_large"

	invalidRequestBodyMessage   = `Request body must be a single JSON object with a string "expression" field`
	missingExpressionMessage    = `The "expression" field is required`
	unsupportedMediaTypeMessage = "Content-Type must be application/json"
	payloadTooLargeMessage      = "Request body is too large"
)

// calculateRequest is the JSON body accepted by POST /api/v1/calculate. A
// pointer distinguishes an absent or null field from an empty expression.
type calculateRequest struct {
	Expression *string `json:"expression"`
}

// calculateResponse echoes the submitted expression and returns its result.
type calculateResponse struct {
	Expression string  `json:"expression"`
	Result     float64 `json:"result"`
}

// handleCalculate returns the handler for POST /api/v1/calculate, which
// evaluates a mathematical expression and returns its result.
//
// It is registered inside the protected /api/v1 group, so authentication and
// rate limiting have already run when the returned handler is reached. Request
// validation errors use the standard JSON error envelope with 4xx statuses;
// errors returned by the calculator engine are mapped to 400 with their
// specific code (invalid_expression, division_by_zero, domain_error,
// numeric_overflow). Only unexpected engine errors become 500 responses, and
// those are logged through the router's configured logger.
func handleCalculate(logger *slog.Logger) http.HandlerFunc {
	if logger == nil {
		logger = slog.Default()
	}

	return func(w http.ResponseWriter, r *http.Request) {
		// Require JSON when a Content-Type is declared. An omitted header is
		// tolerated so simple clients and tests can post a JSON body without it;
		// an explicitly different media type is rejected with 415.
		if !acceptsJSONBody(r.Header.Get("Content-Type")) {
			httpjson.WriteError(w, http.StatusUnsupportedMediaType, unsupportedMediaTypeCode, unsupportedMediaTypeMessage)
			return
		}

		req, ok := decodeCalculateRequest(w, r)
		if !ok {
			return
		}
		if req.Expression == nil {
			httpjson.WriteError(w, http.StatusBadRequest, invalidRequestCode, missingExpressionMessage)
			return
		}

		expression := *req.Expression
		result, err := calculator.Evaluate(expression)
		if err != nil {
			var calcErr *calculator.Error
			if errors.As(err, &calcErr) {
				httpjson.WriteError(w, http.StatusBadRequest, calcErr.Code, calcErr.Error())
				return
			}
			// The engine only returns *calculator.Error for bad input; anything
			// else is a bug. Log it without echoing the expression or internals.
			logger.Error("calculate: unexpected evaluation error", "error", err)
			httpjson.WriteError(w, http.StatusInternalServerError, internalErrorCode, internalErrorMessage)
			return
		}

		httpjson.Write(w, http.StatusOK, calculateResponse{
			Expression: expression,
			Result:     result,
		})
	}
}

// acceptsJSONBody reports whether a Content-Type header allows a JSON body. An
// empty header is accepted; any declared media type must be application/json
// (parameters such as charset are allowed).
func acceptsJSONBody(contentType string) bool {
	if strings.TrimSpace(contentType) == "" {
		return true
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && mediaType == "application/json"
}

// decodeCalculateRequest reads exactly one JSON object from the request body,
// enforces the body-size limit, and rejects unknown fields. It writes the
// error response itself and returns ok=false when the request is invalid.
//
// The body is fully read (bounded by maxCalculateBodyBytes) before JSON
// decoding starts. This guarantees that ANY body larger than the cap returns
// 413 payload_too_large, even when its first bytes are malformed JSON; a
// streaming decoder would otherwise report the earlier syntax error as 400
// before reading far enough to notice the size violation.
func decodeCalculateRequest(w http.ResponseWriter, r *http.Request) (*calculateRequest, bool) {
	// Fast path: reject a declared oversized body before reading it.
	if r.ContentLength > maxCalculateBodyBytes {
		httpjson.WriteError(w, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
		return nil, false
	}

	// Bodies with an unknown length (chunked transfer encoding) are bounded by
	// MaxBytesReader while being read; reading up to limit+1 bytes is enough
	// for MaxBytesReader to report an oversized body. The cap is 16 KiB, so
	// buffering the whole request is cheap.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCalculateBodyBytes))
	if err != nil {
		if isMaxBytesError(err) {
			httpjson.WriteError(w, http.StatusRequestEntityTooLarge, payloadTooLargeCode, payloadTooLargeMessage)
			return nil, false
		}
		// The body could not be read (for example the client disconnected).
		httpjson.WriteError(w, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
		return nil, false
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()

	var req calculateRequest
	if err := dec.Decode(&req); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
		return nil, false
	}

	// A second JSON value (or trailing garbage) is not part of the request.
	// A clean end of input returns io.EOF and is the only acceptable outcome.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		httpjson.WriteError(w, http.StatusBadRequest, invalidRequestCode, invalidRequestBodyMessage)
		return nil, false
	}

	return &req, true
}

// isMaxBytesError reports whether err came from http.MaxBytesReader.
func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}
