// Package config loads and validates the backend configuration from
// environment variables.
//
// Only the variables named by the Env* constants are read. Legacy names from
// earlier milestones (API_KEY, RATE_LIMIT_RPS, RATE_LIMIT_BURST) are
// deliberately ignored: in particular, API_KEY does not satisfy the required
// CALCULATOR_API_KEY setting.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment variable names read by LoadFrom. These are the only names the
// loader recognizes.
const (
	EnvPort               = "PORT"
	EnvAPIKey             = "CALCULATOR_API_KEY"
	EnvRateLimitRequests  = "RATE_LIMIT_REQUESTS"
	EnvRateLimitInterval  = "RATE_LIMIT_INTERVAL"
	EnvCORSAllowedOrigins = "CORS_ALLOWED_ORIGINS"
)

// Default values for optional settings.
const (
	DefaultPort               = 8080
	DefaultRateLimitRequests  = 60
	DefaultRateLimitInterval  = time.Minute
	DefaultCORSAllowedOrigins = "http://localhost:5173,http://127.0.0.1:5173"
)

// configHint tells operators where to fix invalid configuration without ever
// echoing a secret value.
const configHint = "set it in the environment or in backend/.env (copy backend/.env.example)"

// Config holds the validated server configuration.
type Config struct {
	// Port is the TCP port the HTTP server listens on (1-65535).
	Port int
	// APIKey is the shared secret required in the X-API-Key header. It is read
	// only from CALCULATOR_API_KEY, trimmed of surrounding whitespace, has no
	// default, and is never logged.
	APIKey string
	// RateLimitRequests is the token bucket capacity per client key and the
	// number of requests allowed per RateLimitInterval.
	RateLimitRequests int
	// RateLimitInterval is the refill period for RateLimitRequests tokens.
	RateLimitInterval time.Duration
	// CORSAllowedOrigins lists the exact origins allowed by CORS, or ["*"]
	// to allow any origin.
	CORSAllowedOrigins []string
}

// LookupFunc resolves an environment variable by name. It matches the
// signature of os.LookupEnv and lets tests provide a fake environment.
type LookupFunc func(key string) (value string, ok bool)

// Load reads and validates configuration from the process environment.
func Load() (Config, error) {
	return LoadFrom(os.LookupEnv)
}

// LoadFrom reads and validates configuration using lookup. It does not touch
// the process environment, so tests can supply a fake lookup.
//
// Unset and blank optional variables fall back to their defaults. All
// validation errors are reported together so a misconfigured deployment can
// be fixed in one pass; every error names its environment variable and points
// at backend/.env. CALCULATOR_API_KEY is the only accepted API key variable
// and has no default.
func LoadFrom(lookup LookupFunc) (Config, error) {
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}

	cfg := Config{
		Port:               DefaultPort,
		RateLimitRequests:  DefaultRateLimitRequests,
		RateLimitInterval:  DefaultRateLimitInterval,
		CORSAllowedOrigins: defaultCORSOrigins(),
	}
	var errs []error

	if raw, ok := lookup(EnvPort); ok && strings.TrimSpace(raw) != "" {
		port, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, fmt.Errorf("%s must be an integer between 1 and 65535, got %q; %s", EnvPort, raw, configHint))
		} else {
			cfg.Port = port
		}
	}

	if raw, ok := lookup(EnvAPIKey); ok {
		cfg.APIKey = strings.TrimSpace(raw)
	}
	if cfg.APIKey == "" {
		errs = append(errs, fmt.Errorf("%s is required: %s", EnvAPIKey, configHint))
	}

	if raw, ok := lookup(EnvRateLimitRequests); ok && strings.TrimSpace(raw) != "" {
		requests, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || requests < 1 {
			errs = append(errs, fmt.Errorf("%s must be an integer greater than or equal to 1, got %q; %s", EnvRateLimitRequests, raw, configHint))
		} else {
			cfg.RateLimitRequests = requests
		}
	}

	if raw, ok := lookup(EnvRateLimitInterval); ok && strings.TrimSpace(raw) != "" {
		interval, err := time.ParseDuration(strings.TrimSpace(raw))
		if err != nil || interval <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive Go duration such as 1m, 60s, or 500ms, got %q; %s", EnvRateLimitInterval, raw, configHint))
		} else {
			cfg.RateLimitInterval = interval
		}
	}

	if raw, ok := lookup(EnvCORSAllowedOrigins); ok {
		if origins := parseOrigins(raw); len(origins) > 0 {
			cfg.CORSAllowedOrigins = origins
		}
	}

	return cfg, errors.Join(errs...)
}

// Addr returns the listen address for the HTTP server, e.g. ":8080".
func (c Config) Addr() string {
	return ":" + strconv.Itoa(c.Port)
}

// defaultCORSOrigins returns a fresh copy of the default origin list so callers
// cannot mutate shared state.
func defaultCORSOrigins() []string {
	return []string{"http://localhost:5173", "http://127.0.0.1:5173"}
}

// parseOrigins splits a comma-separated origin list, trimming whitespace,
// dropping empty entries, and removing duplicates while preserving order.
func parseOrigins(raw string) []string {
	var origins []string
	seen := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		if _, dup := seen[origin]; dup {
			continue
		}
		seen[origin] = struct{}{}
		origins = append(origins, origin)
	}
	return origins
}
