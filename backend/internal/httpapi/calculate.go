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
	"github.com/munirkarsli/calculator/backend/internal/resultcache"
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
// Cached reports whether the result was served from the in-memory result cache
// instead of being evaluated for this request; it is always present. Result is
// normalized to 15 significant digits (see calculator.NormalizeResult) so the
// JSON number is free of float64 binary noise.
type calculateResponse struct {
	Expression string  `json:"expression"`
	Result     float64 `json:"result"`
	Cached     bool    `json:"cached"`
}

// handleCalculate returns the handler for POST /api/v1/calculate, which
// evaluates a mathematical expression and serves successful results from an
// in-memory TTL cache.
//
// It is registered inside the protected /api/v1 group, so authentication and
// rate limiting have already run when the returned handler is reached. The
// request flow is ordered deliberately:
//
//  1. Content-Type and JSON request validation (400/413/415); failures are
//     never cached.
//  2. calculator.Compile performs lexical and syntax validation (400) before
//     any cache lookup, so a malformed expression can never be answered from a
//     cached entry, even if one was stored under that exact string.
//  3. cache.Get serves a hit as 200 with cached:true and the stored result,
//     without evaluating (and without a second parse). Hits still required
//     authentication and consumed rate-limit quota.
//  4. (*Compiled).Evaluate evaluates a miss; mathematical errors
//     (division_by_zero, domain_error, numeric_overflow) map to 400 and are
//     never cached.
//  5. A successful result is normalized to 15 significant digits with
//     calculator.NormalizeResult (removing float64 binary noise), then stored
//     with cache.Set and returned with cached:false.
//
// There is no single-flight coordination: concurrent cold requests for the same
// expression may all miss, evaluate, and report cached:false; only completed
// results are shared with later requests.
//
// Errors returned by the calculator engine are mapped to 400 with their
// specific code (invalid_expression, division_by_zero, domain_error,
// numeric_overflow). Only unexpected engine errors become 500 responses, and
// those are logged through the router's configured logger. cache must not be
// nil; NewRouter enforces that at construction.
func handleCalculate(logger *slog.Logger, cache *resultcache.Cache) http.HandlerFunc {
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

		// Syntax validation happens before the cache lookup: invalid syntax
		// must always be rejected and never served from a cached value.
		compiled, err := calculator.Compile(expression)
		if err != nil {
			writeCalculatorError(w, logger, err, "compile")
			return
		}

		if result, ok := cache.Get(expression); ok {
			httpjson.Write(w, http.StatusOK, calculateResponse{
				Expression: expression,
				Result:     result,
				Cached:     true,
			})
			return
		}

		result, err := compiled.Evaluate()
		if err != nil {
			writeCalculatorError(w, logger, err, "evaluation")
			return
		}

		// Round away binary floating-point noise (0.1 + 0.2 →
		// 0.30000000000000004, (3*3%)+(4*5%) → 0.29000000000000004) so the
		// result JSON is user friendly. The cache stores the normalized value,
		// so hits and misses return identical numbers.
		result = calculator.NormalizeResult(result)

		cache.Set(expression, result)
		httpjson.Write(w, http.StatusOK, calculateResponse{
			Expression: expression,
			Result:     result,
			Cached:     false,
		})
	}
}

// writeCalculatorError maps a calculator engine error to the response contract:
// a *calculator.Error becomes a 400 carrying its stable code and message;
// anything else is a bug, logged without the expression or internals, and
// returned as a generic 500. stage names the pipeline step for the log entry.
func writeCalculatorError(w http.ResponseWriter, logger *slog.Logger, err error, stage string) {
	var calcErr *calculator.Error
	if errors.As(err, &calcErr) {
		httpjson.WriteError(w, http.StatusBadRequest, calcErr.Code, calcErr.Error())
		return
	}
	logger.Error("calculate: unexpected "+stage+" error", "error", err)
	httpjson.WriteError(w, http.StatusInternalServerError, internalErrorCode, internalErrorMessage)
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
