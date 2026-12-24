package httpapi

import (
	"net/http"

	"github.com/munirkarsli/calculator/backend/internal/httpjson"
)

// healthResponse is the body returned by GET /healthz.
type healthResponse struct {
	Status string `json:"status"`
}

// pingResponse is the body returned by GET /api/v1/ping.
type pingResponse struct {
	Message string `json:"message"`
}

// handleHealth reports that the service is running. It is public and does not
// touch auth, the rate limiter, or any downstream dependency.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, healthResponse{Status: "ok"})
}

// handlePing is a protected, rate-limited liveness check that confirms the
// API key and middleware chain work end to end.
func handlePing(w http.ResponseWriter, _ *http.Request) {
	httpjson.Write(w, http.StatusOK, pingResponse{Message: "pong"})
}
