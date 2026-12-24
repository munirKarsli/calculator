package config

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// lookupFrom builds a LookupFunc over a fixed map, functioning as a fake
// environment without touching the process environment.
func lookupFrom(env map[string]string) LookupFunc {
	return func(key string) (string, bool) {
		value, ok := env[key]
		return value, ok
	}
}

// with returns a copy of base with key set to value.
func with(base map[string]string, key, value string) map[string]string {
	env := make(map[string]string, len(base)+1)
	for k, v := range base {
		env[k] = v
	}
	env[key] = value
	return env
}

func TestConstants(t *testing.T) {
	if EnvPort != "PORT" {
		t.Errorf("EnvPort = %q, want PORT", EnvPort)
	}
	if EnvAPIKey != "CALCULATOR_API_KEY" {
		t.Errorf("EnvAPIKey = %q, want CALCULATOR_API_KEY", EnvAPIKey)
	}
	if EnvRateLimitRequests != "RATE_LIMIT_REQUESTS" {
		t.Errorf("EnvRateLimitRequests = %q, want RATE_LIMIT_REQUESTS", EnvRateLimitRequests)
	}
	if EnvRateLimitInterval != "RATE_LIMIT_INTERVAL" {
		t.Errorf("EnvRateLimitInterval = %q, want RATE_LIMIT_INTERVAL", EnvRateLimitInterval)
	}
	if EnvCORSAllowedOrigins != "CORS_ALLOWED_ORIGINS" {
		t.Errorf("EnvCORSAllowedOrigins = %q, want CORS_ALLOWED_ORIGINS", EnvCORSAllowedOrigins)
	}
	if DefaultPort != 8080 {
		t.Errorf("DefaultPort = %d, want 8080", DefaultPort)
	}
	if DefaultRateLimitRequests != 60 {
		t.Errorf("DefaultRateLimitRequests = %d, want 60", DefaultRateLimitRequests)
	}
	if DefaultRateLimitInterval != time.Minute {
		t.Errorf("DefaultRateLimitInterval = %v, want 1m", DefaultRateLimitInterval)
	}
	if DefaultCORSAllowedOrigins != "http://localhost:5173,http://127.0.0.1:5173" {
		t.Errorf("DefaultCORSAllowedOrigins = %q, want the two localhost origins", DefaultCORSAllowedOrigins)
	}
}

func TestLoadFromDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{EnvAPIKey: "test-secret"}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	if cfg.Port != DefaultPort {
		t.Errorf("Port = %d, want %d", cfg.Port, DefaultPort)
	}
	if cfg.APIKey != "test-secret" {
		t.Errorf("APIKey = %q, want %q", cfg.APIKey, "test-secret")
	}
	if cfg.RateLimitRequests != 60 {
		t.Errorf("RateLimitRequests = %d, want 60", cfg.RateLimitRequests)
	}
	if cfg.RateLimitInterval != time.Minute {
		t.Errorf("RateLimitInterval = %v, want 1m", cfg.RateLimitInterval)
	}
	wantOrigins := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !slices.Equal(cfg.CORSAllowedOrigins, wantOrigins) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, wantOrigins)
	}
}

func TestLoadFromBlankOptionalsFallBackToDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{
		EnvAPIKey:             "test-secret",
		EnvPort:               "   ",
		EnvRateLimitRequests:  "\t",
		EnvRateLimitInterval:  "  ",
		EnvCORSAllowedOrigins: " , ",
	}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	if cfg.Port != DefaultPort || cfg.RateLimitRequests != 60 || cfg.RateLimitInterval != time.Minute {
		t.Errorf("cfg = {Port: %d, Requests: %d, Interval: %v}, want defaults", cfg.Port, cfg.RateLimitRequests, cfg.RateLimitInterval)
	}
	if want := []string{"http://localhost:5173", "http://127.0.0.1:5173"}; !slices.Equal(cfg.CORSAllowedOrigins, want) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, want)
	}
}

func TestLoadFromCustom(t *testing.T) {
	env := map[string]string{
		EnvPort:               " 9090 ",
		EnvAPIKey:             "  spaced-secret  ",
		EnvRateLimitRequests:  " 120 ",
		EnvRateLimitInterval:  " 2m30s ",
		EnvCORSAllowedOrigins: " https://app.example.com , , https://admin.example.com , https://app.example.com ",
	}

	cfg, err := LoadFrom(lookupFrom(env))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	if cfg.Port != 9090 {
		t.Errorf("Port = %d, want 9090", cfg.Port)
	}
	if cfg.APIKey != "spaced-secret" {
		t.Errorf("APIKey = %q, want trimmed %q", cfg.APIKey, "spaced-secret")
	}
	if cfg.RateLimitRequests != 120 {
		t.Errorf("RateLimitRequests = %d, want 120", cfg.RateLimitRequests)
	}
	if cfg.RateLimitInterval != 2*time.Minute+30*time.Second {
		t.Errorf("RateLimitInterval = %v, want 2m30s", cfg.RateLimitInterval)
	}
	wantOrigins := []string{"https://app.example.com", "https://admin.example.com"}
	if !slices.Equal(cfg.CORSAllowedOrigins, wantOrigins) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, wantOrigins)
	}
}

func TestLoadFromIntervalValues(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want time.Duration
	}{
		{name: "minutes", raw: "1m", want: time.Minute},
		{name: "seconds", raw: "60s", want: time.Minute},
		{name: "milliseconds", raw: "500ms", want: 500 * time.Millisecond},
		{name: "compound", raw: "2m30s", want: 2*time.Minute + 30*time.Second},
		{name: "fractional seconds", raw: "1.5s", want: 1500 * time.Millisecond},
		{name: "hours", raw: "1h", want: time.Hour},
		{name: "microseconds", raw: "1us", want: time.Microsecond},
		{name: "surrounding whitespace", raw: "  30s  ", want: 30 * time.Second},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadFrom(lookupFrom(map[string]string{
				EnvAPIKey:            "test-secret",
				EnvRateLimitInterval: tt.raw,
			}))
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}
			if cfg.RateLimitInterval != tt.want {
				t.Errorf("RateLimitInterval = %v, want %v", cfg.RateLimitInterval, tt.want)
			}
		})
	}
}

func TestLoadFromRequestLimitValues(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want int
	}{
		{name: "one", raw: "1", want: 1},
		{name: "sixty", raw: "60", want: 60},
		{name: "trimmed", raw: " 120 ", want: 120},
		{name: "large", raw: "1000000", want: 1000000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadFrom(lookupFrom(map[string]string{
				EnvAPIKey:            "test-secret",
				EnvRateLimitRequests: tt.raw,
			}))
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}
			if cfg.RateLimitRequests != tt.want {
				t.Errorf("RateLimitRequests = %d, want %d", cfg.RateLimitRequests, tt.want)
			}
		})
	}
}

func TestLoadFromBoundaryValues(t *testing.T) {
	t.Run("minimum values", func(t *testing.T) {
		cfg, err := LoadFrom(lookupFrom(map[string]string{
			EnvAPIKey:            "test-secret",
			EnvPort:              "1",
			EnvRateLimitRequests: "1",
			EnvRateLimitInterval: "1ns",
		}))
		if err != nil {
			t.Fatalf("LoadFrom() error = %v", err)
		}
		if cfg.Port != 1 || cfg.RateLimitRequests != 1 || cfg.RateLimitInterval != time.Nanosecond {
			t.Errorf("cfg = {Port: %d, Requests: %d, Interval: %v}, want {1, 1, 1ns}", cfg.Port, cfg.RateLimitRequests, cfg.RateLimitInterval)
		}
	})

	t.Run("maximum port", func(t *testing.T) {
		cfg, err := LoadFrom(lookupFrom(map[string]string{
			EnvAPIKey: "test-secret",
			EnvPort:   "65535",
		}))
		if err != nil {
			t.Fatalf("LoadFrom() error = %v", err)
		}
		if cfg.Port != 65535 {
			t.Errorf("Port = %d, want 65535", cfg.Port)
		}
	})

	t.Run("long interval", func(t *testing.T) {
		cfg, err := LoadFrom(lookupFrom(map[string]string{
			EnvAPIKey:            "test-secret",
			EnvRateLimitRequests: "1000000",
			EnvRateLimitInterval: "24h",
		}))
		if err != nil {
			t.Fatalf("LoadFrom() error = %v", err)
		}
		if cfg.RateLimitRequests != 1000000 || cfg.RateLimitInterval != 24*time.Hour {
			t.Errorf("cfg = {Requests: %d, Interval: %v}, want {1000000, 24h}", cfg.RateLimitRequests, cfg.RateLimitInterval)
		}
	})
}

func TestLoadFromCORSParsing(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "wildcard",
			raw:  "*",
			want: []string{"*"},
		},
		{
			name: "wildcard with surrounding whitespace",
			raw:  "  *  ",
			want: []string{"*"},
		},
		{
			name: "single origin",
			raw:  "https://app.example.com",
			want: []string{"https://app.example.com"},
		},
		{
			name: "empty entries are dropped",
			raw:  "https://a.example.com,,  ,https://b.example.com,",
			want: []string{"https://a.example.com", "https://b.example.com"},
		},
		{
			name: "duplicates are removed",
			raw:  "https://a.example.com, https://a.example.com",
			want: []string{"https://a.example.com"},
		},
		{
			name: "blank falls back to defaults",
			raw:  "   ",
			want: []string{"http://localhost:5173", "http://127.0.0.1:5173"},
		},
		{
			name: "only commas falls back to defaults",
			raw:  " , , ",
			want: []string{"http://localhost:5173", "http://127.0.0.1:5173"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := LoadFrom(lookupFrom(map[string]string{
				EnvAPIKey:             "test-secret",
				EnvCORSAllowedOrigins: tt.raw,
			}))
			if err != nil {
				t.Fatalf("LoadFrom() error = %v", err)
			}
			if !slices.Equal(cfg.CORSAllowedOrigins, tt.want) {
				t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, tt.want)
			}
		})
	}
}

func TestLoadFromValidationErrors(t *testing.T) {
	base := map[string]string{EnvAPIKey: "test-secret"}

	tests := []struct {
		name string
		env  map[string]string
		want []string // substrings that must appear in the error message
	}{
		{
			name: "missing API key",
			env:  map[string]string{},
			want: []string{"CALCULATOR_API_KEY", "required", "backend/.env"},
		},
		{
			name: "empty API key",
			env:  map[string]string{EnvAPIKey: ""},
			want: []string{"CALCULATOR_API_KEY", "required", "backend/.env"},
		},
		{
			name: "blank API key",
			env:  map[string]string{EnvAPIKey: "  \t "},
			want: []string{"CALCULATOR_API_KEY", "required", "backend/.env"},
		},
		{
			name: "legacy API_KEY does not satisfy the requirement",
			env:  map[string]string{"API_KEY": "legacy-secret"},
			want: []string{"CALCULATOR_API_KEY", "backend/.env"},
		},
		{
			name: "non-numeric PORT",
			env:  with(base, EnvPort, "abc"),
			want: []string{"PORT", "backend/.env"},
		},
		{
			name: "zero PORT",
			env:  with(base, EnvPort, "0"),
			want: []string{"PORT", "backend/.env"},
		},
		{
			name: "negative PORT",
			env:  with(base, EnvPort, "-1"),
			want: []string{"PORT", "backend/.env"},
		},
		{
			name: "too large PORT",
			env:  with(base, EnvPort, "65536"),
			want: []string{"PORT", "backend/.env"},
		},
		{
			name: "fractional PORT",
			env:  with(base, EnvPort, "8080.5"),
			want: []string{"PORT", "backend/.env"},
		},
		{
			name: "non-numeric RATE_LIMIT_REQUESTS",
			env:  with(base, EnvRateLimitRequests, "many"),
			want: []string{"RATE_LIMIT_REQUESTS", "backend/.env"},
		},
		{
			name: "zero RATE_LIMIT_REQUESTS",
			env:  with(base, EnvRateLimitRequests, "0"),
			want: []string{"RATE_LIMIT_REQUESTS", "backend/.env"},
		},
		{
			name: "negative RATE_LIMIT_REQUESTS",
			env:  with(base, EnvRateLimitRequests, "-5"),
			want: []string{"RATE_LIMIT_REQUESTS", "backend/.env"},
		},
		{
			name: "fractional RATE_LIMIT_REQUESTS",
			env:  with(base, EnvRateLimitRequests, "1.5"),
			want: []string{"RATE_LIMIT_REQUESTS", "backend/.env"},
		},
		{
			name: "overflowing RATE_LIMIT_REQUESTS",
			env:  with(base, EnvRateLimitRequests, "99999999999999999999"),
			want: []string{"RATE_LIMIT_REQUESTS", "backend/.env"},
		},
		{
			name: "zero RATE_LIMIT_INTERVAL",
			env:  with(base, EnvRateLimitInterval, "0s"),
			want: []string{"RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "bare zero RATE_LIMIT_INTERVAL",
			env:  with(base, EnvRateLimitInterval, "0"),
			want: []string{"RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "negative RATE_LIMIT_INTERVAL",
			env:  with(base, EnvRateLimitInterval, "-1m"),
			want: []string{"RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "garbage RATE_LIMIT_INTERVAL",
			env:  with(base, EnvRateLimitInterval, "garbage"),
			want: []string{"RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "missing unit RATE_LIMIT_INTERVAL",
			env:  with(base, EnvRateLimitInterval, "60"),
			want: []string{"RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "unknown unit RATE_LIMIT_INTERVAL",
			env:  with(base, EnvRateLimitInterval, "1x"),
			want: []string{"RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "all invalid values are reported together",
			env: map[string]string{
				EnvPort:              "0",
				EnvRateLimitRequests: "0",
				EnvRateLimitInterval: "-1s",
			},
			want: []string{"CALCULATOR_API_KEY", "PORT", "RATE_LIMIT_REQUESTS", "RATE_LIMIT_INTERVAL", "backend/.env"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(tt.env))
			if err == nil {
				t.Fatal("LoadFrom() error = nil, want validation error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %q", err, want)
				}
			}
		})
	}
}

func TestLoadFromErrorsNeverExposeAPIKey(t *testing.T) {
	const secret = "super-secret-api-key-value"

	tests := []struct {
		name string
		env  map[string]string
	}{
		{
			name: "invalid port with valid key",
			env:  map[string]string{EnvAPIKey: secret, EnvPort: "0"},
		},
		{
			name: "invalid requests with valid key",
			env:  map[string]string{EnvAPIKey: secret, EnvRateLimitRequests: "0"},
		},
		{
			name: "invalid interval with valid key",
			env:  map[string]string{EnvAPIKey: secret, EnvRateLimitInterval: "nope"},
		},
		{
			name: "missing new key with legacy value",
			env:  map[string]string{"API_KEY": secret},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := LoadFrom(lookupFrom(tt.env))
			if err == nil {
				t.Fatal("LoadFrom() error = nil, want validation error")
			}
			if strings.Contains(err.Error(), secret) {
				t.Errorf("config error exposed the API key: %v", err)
			}
		})
	}
}

func TestLoadFromIgnoresLegacyEnvNames(t *testing.T) {
	t.Run("legacy API_KEY alone does not satisfy the requirement", func(t *testing.T) {
		_, err := LoadFrom(lookupFrom(map[string]string{"API_KEY": "legacy-secret"}))
		if err == nil {
			t.Fatal("LoadFrom() error = nil, want missing CALCULATOR_API_KEY error")
		}
		if !strings.Contains(err.Error(), EnvAPIKey) {
			t.Errorf("error %q does not mention %s", err, EnvAPIKey)
		}
		if strings.Contains(err.Error(), "legacy-secret") {
			t.Errorf("error leaked legacy key value: %v", err)
		}
	})

	t.Run("new key wins over legacy API_KEY", func(t *testing.T) {
		cfg, err := LoadFrom(lookupFrom(map[string]string{
			EnvAPIKey: "new-secret",
			"API_KEY": "legacy-secret",
		}))
		if err != nil {
			t.Fatalf("LoadFrom() error = %v", err)
		}
		if cfg.APIKey != "new-secret" {
			t.Errorf("APIKey = %q, want %q", cfg.APIKey, "new-secret")
		}
	})

	t.Run("legacy rate limit names do not override defaults", func(t *testing.T) {
		cfg, err := LoadFrom(lookupFrom(map[string]string{
			EnvAPIKey:          "test-secret",
			"API_KEY":          "legacy-secret",
			"RATE_LIMIT_RPS":   "99",
			"RATE_LIMIT_BURST": "99",
		}))
		if err != nil {
			t.Fatalf("LoadFrom() error = %v", err)
		}
		if cfg.APIKey != "test-secret" {
			t.Errorf("APIKey = %q, want %q", cfg.APIKey, "test-secret")
		}
		if cfg.RateLimitRequests != DefaultRateLimitRequests {
			t.Errorf("RateLimitRequests = %d, want default %d", cfg.RateLimitRequests, DefaultRateLimitRequests)
		}
		if cfg.RateLimitInterval != DefaultRateLimitInterval {
			t.Errorf("RateLimitInterval = %v, want default %v", cfg.RateLimitInterval, DefaultRateLimitInterval)
		}
		if cfg.Port != DefaultPort {
			t.Errorf("Port = %d, want default %d", cfg.Port, DefaultPort)
		}
	})

	t.Run("new rate limit names win over legacy names", func(t *testing.T) {
		cfg, err := LoadFrom(lookupFrom(map[string]string{
			EnvAPIKey:            "test-secret",
			EnvRateLimitRequests: "120",
			EnvRateLimitInterval: "30s",
			"RATE_LIMIT_RPS":     "99",
			"RATE_LIMIT_BURST":   "99",
		}))
		if err != nil {
			t.Fatalf("LoadFrom() error = %v", err)
		}
		if cfg.RateLimitRequests != 120 || cfg.RateLimitInterval != 30*time.Second {
			t.Errorf("cfg = {Requests: %d, Interval: %v}, want {120, 30s}", cfg.RateLimitRequests, cfg.RateLimitInterval)
		}
	})
}

func TestLoadFromNilLookup(t *testing.T) {
	_, err := LoadFrom(nil)
	if err == nil || !strings.Contains(err.Error(), EnvAPIKey) {
		t.Fatalf("LoadFrom(nil) error = %v, want missing %s error", err, EnvAPIKey)
	}
	if !strings.Contains(err.Error(), "backend/.env") {
		t.Errorf("error %q does not mention backend/.env", err)
	}
}

func TestLoadReadsProcessEnv(t *testing.T) {
	t.Setenv(EnvAPIKey, "env-secret")
	t.Setenv(EnvPort, "9090")
	t.Setenv(EnvRateLimitRequests, "120")
	t.Setenv(EnvRateLimitInterval, "30s")
	t.Setenv(EnvCORSAllowedOrigins, "https://example.com")

	// Legacy names in the process environment must not interfere.
	t.Setenv("API_KEY", "legacy-secret")
	t.Setenv("RATE_LIMIT_RPS", "99")
	t.Setenv("RATE_LIMIT_BURST", "99")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 9090 || cfg.APIKey != "env-secret" || cfg.RateLimitRequests != 120 || cfg.RateLimitInterval != 30*time.Second {
		t.Errorf("Load() = %+v, want values from the process environment", cfg)
	}
	if !slices.Equal(cfg.CORSAllowedOrigins, []string{"https://example.com"}) {
		t.Errorf("CORSAllowedOrigins = %v, want [https://example.com]", cfg.CORSAllowedOrigins)
	}
}

func TestLoadRequiresAPIKeyFromProcessEnv(t *testing.T) {
	// An empty CALCULATOR_API_KEY is treated as unset, and the legacy API_KEY
	// must not satisfy the requirement.
	t.Setenv(EnvAPIKey, "")
	t.Setenv("API_KEY", "legacy-secret")

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want missing CALCULATOR_API_KEY error")
	}
	if !strings.Contains(err.Error(), EnvAPIKey) {
		t.Errorf("error %q does not mention %s", err, EnvAPIKey)
	}
	if strings.Contains(err.Error(), "legacy-secret") {
		t.Errorf("error leaked legacy key value: %v", err)
	}
}

func TestConfigAddr(t *testing.T) {
	if got := (Config{Port: 8080}).Addr(); got != ":8080" {
		t.Errorf("Addr() = %q, want %q", got, ":8080")
	}
	if got := (Config{Port: 18080}).Addr(); got != ":18080" {
		t.Errorf("Addr() = %q, want %q", got, ":18080")
	}
}
