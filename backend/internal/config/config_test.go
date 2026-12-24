package config

import (
	"slices"
	"strings"
	"testing"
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

func TestLoadFromDefaults(t *testing.T) {
	cfg, err := LoadFrom(lookupFrom(map[string]string{"API_KEY": "secret"}))
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}

	if cfg.Port != DefaultPort {
		t.Errorf("Port = %d, want %d", cfg.Port, DefaultPort)
	}
	if cfg.APIKey != "secret" {
		t.Errorf("APIKey = %q, want %q", cfg.APIKey, "secret")
	}
	if cfg.RateLimitRPS != DefaultRateLimitRPS {
		t.Errorf("RateLimitRPS = %v, want %v", cfg.RateLimitRPS, DefaultRateLimitRPS)
	}
	if cfg.RateLimitBurst != DefaultRateLimitBurst {
		t.Errorf("RateLimitBurst = %d, want %d", cfg.RateLimitBurst, DefaultRateLimitBurst)
	}
	wantOrigins := []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	if !slices.Equal(cfg.CORSAllowedOrigins, wantOrigins) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, wantOrigins)
	}
}

func TestLoadFromCustom(t *testing.T) {
	env := map[string]string{
		"PORT":                 " 9090 ",
		"API_KEY":              "  spaced-secret  ",
		"RATE_LIMIT_RPS":       "2.5",
		"RATE_LIMIT_BURST":     "3",
		"CORS_ALLOWED_ORIGINS": " https://app.example.com , , https://admin.example.com , https://app.example.com ",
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
	if cfg.RateLimitRPS != 2.5 {
		t.Errorf("RateLimitRPS = %v, want 2.5", cfg.RateLimitRPS)
	}
	if cfg.RateLimitBurst != 3 {
		t.Errorf("RateLimitBurst = %d, want 3", cfg.RateLimitBurst)
	}
	wantOrigins := []string{"https://app.example.com", "https://admin.example.com"}
	if !slices.Equal(cfg.CORSAllowedOrigins, wantOrigins) {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.CORSAllowedOrigins, wantOrigins)
	}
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
				"API_KEY":              "secret",
				"CORS_ALLOWED_ORIGINS": tt.raw,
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

func TestLoadFromBoundaryValues(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{"minimum port and burst", map[string]string{"API_KEY": "k", "PORT": "1", "RATE_LIMIT_BURST": "1", "RATE_LIMIT_RPS": "0.001"}},
		{"maximum port", map[string]string{"API_KEY": "k", "PORT": "65535"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := LoadFrom(lookupFrom(tt.env)); err != nil {
				t.Errorf("LoadFrom() error = %v, want nil", err)
			}
		})
	}
}

func TestLoadFromValidationErrors(t *testing.T) {
	base := map[string]string{"API_KEY": "secret"}

	tests := []struct {
		name string
		env  map[string]string
		want []string // substrings that must appear in the error message
	}{
		{
			name: "missing API_KEY",
			env:  map[string]string{},
			want: []string{"API_KEY", "backend/.env"},
		},
		{
			name: "empty API_KEY",
			env:  map[string]string{"API_KEY": ""},
			want: []string{"API_KEY", "backend/.env"},
		},
		{
			name: "blank API_KEY",
			env:  map[string]string{"API_KEY": "   "},
			want: []string{"API_KEY", "backend/.env"},
		},
		{
			name: "non-numeric PORT",
			env:  with(base, "PORT", "abc"),
			want: []string{"PORT"},
		},
		{
			name: "zero PORT",
			env:  with(base, "PORT", "0"),
			want: []string{"PORT"},
		},
		{
			name: "negative PORT",
			env:  with(base, "PORT", "-1"),
			want: []string{"PORT"},
		},
		{
			name: "too large PORT",
			env:  with(base, "PORT", "65536"),
			want: []string{"PORT"},
		},
		{
			name: "fractional PORT",
			env:  with(base, "PORT", "8080.5"),
			want: []string{"PORT"},
		},
		{
			name: "non-numeric RATE_LIMIT_RPS",
			env:  with(base, "RATE_LIMIT_RPS", "fast"),
			want: []string{"RATE_LIMIT_RPS"},
		},
		{
			name: "zero RATE_LIMIT_RPS",
			env:  with(base, "RATE_LIMIT_RPS", "0"),
			want: []string{"RATE_LIMIT_RPS"},
		},
		{
			name: "negative RATE_LIMIT_RPS",
			env:  with(base, "RATE_LIMIT_RPS", "-2"),
			want: []string{"RATE_LIMIT_RPS"},
		},
		{
			name: "NaN RATE_LIMIT_RPS",
			env:  with(base, "RATE_LIMIT_RPS", "NaN"),
			want: []string{"RATE_LIMIT_RPS"},
		},
		{
			name: "infinite RATE_LIMIT_RPS",
			env:  with(base, "RATE_LIMIT_RPS", "Inf"),
			want: []string{"RATE_LIMIT_RPS"},
		},
		{
			name: "non-numeric RATE_LIMIT_BURST",
			env:  with(base, "RATE_LIMIT_BURST", "many"),
			want: []string{"RATE_LIMIT_BURST"},
		},
		{
			name: "zero RATE_LIMIT_BURST",
			env:  with(base, "RATE_LIMIT_BURST", "0"),
			want: []string{"RATE_LIMIT_BURST"},
		},
		{
			name: "negative RATE_LIMIT_BURST",
			env:  with(base, "RATE_LIMIT_BURST", "-3"),
			want: []string{"RATE_LIMIT_BURST"},
		},
		{
			name: "fractional RATE_LIMIT_BURST",
			env:  with(base, "RATE_LIMIT_BURST", "1.5"),
			want: []string{"RATE_LIMIT_BURST"},
		},
		{
			name: "all invalid values are reported together",
			env:  map[string]string{"PORT": "0", "RATE_LIMIT_RPS": "0", "RATE_LIMIT_BURST": "0"},
			want: []string{"API_KEY", "PORT", "RATE_LIMIT_RPS", "RATE_LIMIT_BURST"},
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

func TestLoadFromNilLookup(t *testing.T) {
	_, err := LoadFrom(nil)
	if err == nil || !strings.Contains(err.Error(), "API_KEY") {
		t.Fatalf("LoadFrom(nil) error = %v, want missing API_KEY error", err)
	}
}

func TestLoadReadsProcessEnv(t *testing.T) {
	t.Setenv("API_KEY", "env-key")
	t.Setenv("PORT", "9090")
	t.Setenv("RATE_LIMIT_RPS", "2.5")
	t.Setenv("RATE_LIMIT_BURST", "4")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://example.com")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 9090 || cfg.APIKey != "env-key" || cfg.RateLimitRPS != 2.5 || cfg.RateLimitBurst != 4 {
		t.Errorf("Load() = %+v, want values from process environment", cfg)
	}
	if !slices.Equal(cfg.CORSAllowedOrigins, []string{"https://example.com"}) {
		t.Errorf("CORSAllowedOrigins = %v, want [https://example.com]", cfg.CORSAllowedOrigins)
	}
}

func TestConfigAddr(t *testing.T) {
	if got := (Config{Port: 8080}).Addr(); got != ":8080" {
		t.Errorf("Addr() = %q, want %q", got, ":8080")
	}
}
