// Package config loads and validates the backend configuration from
// environment variables.
package config

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// Default values for optional settings.
const (
	DefaultPort               = 8080
	DefaultRateLimitRPS       = 5.0
	DefaultRateLimitBurst     = 10
	DefaultCORSAllowedOrigins = "http://localhost:5173,http://127.0.0.1:5173"
)

// Config holds the validated server configuration.
type Config struct {
	// Port is the TCP port the HTTP server listens on (1-65535).
	Port int
	// APIKey is the shared secret required in the X-API-Key header. It is
	// trimmed of surrounding whitespace and is never logged.
	APIKey string
	// RateLimitRPS is the token bucket refill rate in tokens per second.
	RateLimitRPS float64
	// RateLimitBurst is the token bucket capacity per API key.
	RateLimitBurst int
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
// be fixed in one pass.
func LoadFrom(lookup LookupFunc) (Config, error) {
	if lookup == nil {
		lookup = func(string) (string, bool) { return "", false }
	}

	cfg := Config{
		Port:               DefaultPort,
		RateLimitRPS:       DefaultRateLimitRPS,
		RateLimitBurst:     DefaultRateLimitBurst,
		CORSAllowedOrigins: defaultCORSOrigins(),
	}
	var errs []error

	if raw, ok := lookup("PORT"); ok && strings.TrimSpace(raw) != "" {
		port, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || port < 1 || port > 65535 {
			errs = append(errs, fmt.Errorf("PORT must be an integer between 1 and 65535, got %q", raw))
		} else {
			cfg.Port = port
		}
	}

	if raw, ok := lookup("API_KEY"); ok {
		cfg.APIKey = strings.TrimSpace(raw)
	}
	if cfg.APIKey == "" {
		errs = append(errs, errors.New("API_KEY is required: set it in the environment or in backend/.env (copy backend/.env.example)"))
	}

	if raw, ok := lookup("RATE_LIMIT_RPS"); ok && strings.TrimSpace(raw) != "" {
		rps, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsNaN(rps) || math.IsInf(rps, 0) || rps <= 0 {
			errs = append(errs, fmt.Errorf("RATE_LIMIT_RPS must be a finite number greater than 0, got %q", raw))
		} else {
			cfg.RateLimitRPS = rps
		}
	}

	if raw, ok := lookup("RATE_LIMIT_BURST"); ok && strings.TrimSpace(raw) != "" {
		burst, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || burst < 1 {
			errs = append(errs, fmt.Errorf("RATE_LIMIT_BURST must be an integer greater than or equal to 1, got %q", raw))
		} else {
			cfg.RateLimitBurst = burst
		}
	}

	if raw, ok := lookup("CORS_ALLOWED_ORIGINS"); ok {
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
