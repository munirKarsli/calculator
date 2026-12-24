package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/config"
)

const testServerAPIKey = "server-test-secret-key"

// testServerConfig returns a small, valid configuration for composition tests.
func testServerConfig() config.Config {
	return config.Config{
		Port:               8080,
		APIKey:             testServerAPIKey,
		RateLimitRequests:  3,
		RateLimitInterval:  time.Minute,
		CORSAllowedOrigins: []string{"http://localhost:5173"},
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func bufferLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, nil))
}

// testHTTPClient returns a loopback-only HTTP client with a generous timeout so
// a broken server fails the test instead of hanging it.
func testHTTPClient(t *testing.T) *http.Client {
	t.Helper()
	transport := &http.Transport{Proxy: nil}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Timeout: 5 * time.Second, Transport: transport}
}

// serverRequest serves one request through h directly.
func serverRequest(h http.Handler, method, target, remoteAddr string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// serverRequestWithBody serves one request with a body through h directly.
func serverRequestWithBody(h http.Handler, method, target, remoteAddr, body string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// clearServerEnv blanks every variable the config loader reads so run() tests
// are isolated from the surrounding environment. t.Setenv restores them.
func clearServerEnv(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		config.EnvPort,
		config.EnvAPIKey,
		config.EnvRateLimitRequests,
		config.EnvRateLimitInterval,
		config.EnvCORSAllowedOrigins,
	} {
		t.Setenv(name, "")
	}
}

// TestNewServerWiringAndTimeouts checks that the composition root builds a
// server with production timeouts and wires config into the router, limiter,
// auth, and CORS layers.
func TestNewServerWiringAndTimeouts(t *testing.T) {
	cfg := testServerConfig()
	logger := discardLogger()
	srv := newServer(cfg, logger)

	if srv.Handler == nil {
		t.Fatal("Handler = nil, want configured router")
	}
	if srv.Addr != ":8080" {
		t.Errorf("Addr = %q, want %q", srv.Addr, ":8080")
	}
	timeouts := []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{name: "ReadHeaderTimeout", got: srv.ReadHeaderTimeout, want: 5 * time.Second},
		{name: "ReadTimeout", got: srv.ReadTimeout, want: 10 * time.Second},
		{name: "WriteTimeout", got: srv.WriteTimeout, want: 15 * time.Second},
		{name: "IdleTimeout", got: srv.IdleTimeout, want: 60 * time.Second},
	}
	for _, tt := range timeouts {
		if tt.got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, tt.got, tt.want)
		}
	}

	// Public health endpoint is wired and exempt from rate limiting.
	rec := serverRequest(srv.Handler, http.MethodGet, "/healthz", "198.51.100.1:1000", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != `{"status":"ok"}` {
		t.Errorf("health body = %q, want %q", got, `{"status":"ok"}`)
	}

	// Auth uses the configured key.
	rec = serverRequest(srv.Handler, http.MethodGet, "/api/v1/ping", "198.51.100.1:1001", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated ping status = %d, want 401", rec.Code)
	}
	rec = serverRequest(srv.Handler, http.MethodGet, "/api/v1/ping", "198.51.100.1:1002", map[string]string{"X-API-Key": "wrong-key"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-key ping status = %d, want 401", rec.Code)
	}

	// The per-client-IP limiter uses the configured requests-per-interval.
	rec = serverRequest(srv.Handler, http.MethodGet, "/api/v1/ping", "198.51.100.1:1003", map[string]string{"X-API-Key": testServerAPIKey})
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated ping status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-RateLimit-Limit"); got != "3" {
		t.Errorf("X-RateLimit-Limit = %q, want %q", got, "3")
	}
	if got := rec.Header().Get("X-RateLimit-Remaining"); got != "2" {
		t.Errorf("X-RateLimit-Remaining = %q, want %q", got, "2")
	}

	// A different client IP has an independent bucket.
	rec = serverRequest(srv.Handler, http.MethodGet, "/api/v1/ping", "198.51.100.2:1000", map[string]string{"X-API-Key": testServerAPIKey})
	if rec.Code != http.StatusOK {
		t.Fatalf("second client ping status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("X-RateLimit-Remaining"); got != "2" {
		t.Errorf("second client X-RateLimit-Remaining = %q, want %q", got, "2")
	}

	// CORS uses the configured allowed origins.
	rec = serverRequest(srv.Handler, http.MethodOptions, "/api/v1/calculate", "198.51.100.1:1004", map[string]string{
		"Origin":                        "http://localhost:5173",
		"Access-Control-Request-Method": "POST",
	})
	if rec.Code != http.StatusNoContent {
		t.Errorf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Errorf("Access-Control-Allow-Origin = %q, want configured origin", got)
	}
}

// TestNewServerWiresDefaultResultCache checks that the composition root builds
// the router with a working default-TTL result cache: identical calculations
// return cached:false first and cached:true second through the full
// auth/rate-limit stack.
func TestNewServerWiresDefaultResultCache(t *testing.T) {
	srv := newServer(testServerConfig(), discardLogger())

	headers := map[string]string{
		"X-API-Key":    testServerAPIKey,
		"Content-Type": "application/json",
	}
	const (
		remoteAddr = "198.51.100.7:2000"
		body       = `{"expression":"6 * 7"}`
	)

	first := serverRequestWithBody(srv.Handler, http.MethodPost, "/api/v1/calculate", remoteAddr, body, headers)
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want 200; body = %s", first.Code, first.Body.String())
	}
	if got := first.Body.String(); got != `{"expression":"6 * 7","result":42,"cached":false}` {
		t.Errorf("first body = %q, want cached:false response", got)
	}

	second := serverRequestWithBody(srv.Handler, http.MethodPost, "/api/v1/calculate", remoteAddr, body, headers)
	if second.Code != http.StatusOK {
		t.Fatalf("second status = %d, want 200; body = %s", second.Code, second.Body.String())
	}
	if got := second.Body.String(); got != `{"expression":"6 * 7","result":42,"cached":true}` {
		t.Errorf("second body = %q, want cached:true response", got)
	}

	// Each server gets its own cache: a second server must evaluate the same
	// expression instead of sharing the first server's cached entry.
	other := newServer(testServerConfig(), discardLogger())
	fresh := serverRequestWithBody(other.Handler, http.MethodPost, "/api/v1/calculate", remoteAddr, body, headers)
	if fresh.Code != http.StatusOK {
		t.Fatalf("second server status = %d, want 200; body = %s", fresh.Code, fresh.Body.String())
	}
	if got := fresh.Body.String(); got != `{"expression":"6 * 7","result":42,"cached":false}` {
		t.Errorf("second server body = %q, want cached:false (caches must not be shared)", got)
	}

	// Authentication is still enforced before the cache is consulted.
	unauth := serverRequestWithBody(srv.Handler, http.MethodPost, "/api/v1/calculate", remoteAddr, body, map[string]string{"Content-Type": "application/json"})
	if unauth.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated status = %d, want 401", unauth.Code)
	}
}

// TestServeGracefulShutdownOnSignal starts serve on a pre-bound loopback
// listener, exercises the real router over HTTP, then delivers a signal on the
// injected channel. Because the listener is bound before serve starts, the
// client connects immediately without polling or sleeping.
func TestServeGracefulShutdownOnSignal(t *testing.T) {
	cfg := testServerConfig()
	var logs bytes.Buffer
	logger := bufferLogger(&logs)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	sigCh := make(chan os.Signal, 1)
	serveResult := make(chan error, 1)
	go func() {
		serveResult <- serve(cfg, logger, ln, sigCh)
	}()

	client := testHTTPClient(t)
	baseURL := "http://" + ln.Addr().String()

	resp, err := client.Get(baseURL + "/healthz")
	if err != nil {
		t.Fatalf("health request: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read health body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != `{"status":"ok"}` {
		t.Fatalf("health response = %d %q, want 200 %q", resp.StatusCode, body, `{"status":"ok"}`)
	}

	req, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/ping", nil)
	if err != nil {
		t.Fatalf("build ping request: %v", err)
	}
	req.Header.Set("X-API-Key", testServerAPIKey)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("ping request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ping status = %d, want 200", resp.StatusCode)
	}
	if got := resp.Header.Get("X-RateLimit-Limit"); got != "3" {
		t.Errorf("ping X-RateLimit-Limit = %q, want %q", got, "3")
	}

	// Trigger the shutdown path through the injected signal channel.
	sigCh <- os.Interrupt

	select {
	case err := <-serveResult:
		if err != nil {
			t.Fatalf("serve() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve() did not return within 5s of the shutdown signal")
	}

	logOutput := logs.String()
	for _, want := range []string{
		"server listening",
		"shutdown signal received",
		"signal=interrupt",
		"server stopped",
		"path=/healthz",
		"path=/api/v1/ping",
		"status=200",
	} {
		if !strings.Contains(logOutput, want) {
			t.Errorf("logs missing %q:\n%s", want, logOutput)
		}
	}
	if strings.Contains(logOutput, testServerAPIKey) {
		t.Errorf("logs contain the API key:\n%s", logOutput)
	}

	// Once shutdown completes the listening socket must be closed.
	if conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		conn.Close()
		t.Error("listener is still accepting connections after shutdown")
	}
}

// TestServeReturnsErrorWhenListenerClosed covers the non-signal branch of
// serve: if accepting fails (here the listener was closed before serving), the
// error is wrapped and returned instead of being treated as a clean shutdown.
func TestServeReturnsErrorWhenListenerClosed(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}

	sigCh := make(chan os.Signal, 1)
	err = serve(testServerConfig(), discardLogger(), ln, sigCh)
	if err == nil {
		t.Fatal("serve() error = nil, want an accept error")
	}
	if !strings.Contains(err.Error(), "serve on :8080") {
		t.Errorf("serve() error = %v, want it to mention the listen address", err)
	}
	if errors.Is(err, http.ErrServerClosed) {
		t.Errorf("serve() error = %v, must not be reported as a clean shutdown", err)
	}
}

// TestShutdownServerDrainsInFlightRequest verifies graceful shutdown waits for
// an active request: the request completes with its full response after the
// handler is released, and shutdownServer returns nil once the server closes.
func TestShutdownServerDrainsInFlightRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseHandler := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseHandler()

	srv := &http.Server{
		Addr: "test-drain",
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("done"))
		}),
	}
	shutdownStarted := make(chan struct{})
	srv.RegisterOnShutdown(func() { close(shutdownStarted) })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	defer srv.Close()

	client := testHTTPClient(t)
	type response struct {
		status int
		body   string
		err    error
	}
	respCh := make(chan response, 1)
	go func() {
		resp, err := client.Get("http://" + ln.Addr().String() + "/work")
		if err != nil {
			respCh <- response{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		respCh <- response{status: resp.StatusCode, body: string(body), err: err}
	}()

	<-started // handler is now in flight

	shutdownCh := make(chan error, 1)
	go func() { shutdownCh <- shutdownServer(srv, errCh, 5*time.Second) }()

	select {
	case <-shutdownStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown did not start")
	}

	// Shutdown must wait for the active handler, so the request cannot have
	// completed before we release it.
	select {
	case resp := <-respCh:
		t.Fatalf("in-flight request completed before handler release: %+v", resp)
	default:
	}

	releaseHandler()

	resp := <-respCh
	if resp.err != nil {
		t.Fatalf("in-flight request error = %v", resp.err)
	}
	if resp.status != http.StatusOK || resp.body != "done" {
		t.Errorf("in-flight response = %d %q, want 200 %q", resp.status, resp.body, "done")
	}

	select {
	case err := <-shutdownCh:
		if err != nil {
			t.Errorf("shutdownServer() error = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdownServer did not return after handler release")
	}
}

// TestShutdownServerTimeout verifies that a handler which never finishes is
// cut off by the graceful-shutdown timeout: the server is force-closed and the
// deadline error is returned.
func TestShutdownServerTimeout(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseHandler := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseHandler()

	srv := &http.Server{
		Addr: "test-timeout",
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusOK)
		}),
	}
	shutdownStarted := make(chan struct{})
	srv.RegisterOnShutdown(func() { close(shutdownStarted) })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	defer srv.Close()

	client := testHTTPClient(t)
	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		resp, err := client.Get("http://" + ln.Addr().String() + "/slow")
		if err == nil {
			resp.Body.Close()
		}
	}()

	<-started

	shutdownCh := make(chan error, 1)
	go func() { shutdownCh <- shutdownServer(srv, errCh, 25*time.Millisecond) }()

	select {
	case <-shutdownStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown did not start")
	}

	select {
	case err := <-shutdownCh:
		if err == nil {
			t.Fatal("shutdownServer() error = nil, want a timeout error")
		}
		if !strings.Contains(err.Error(), "graceful shutdown") {
			t.Errorf("shutdownServer() error = %v, want graceful shutdown context", err)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("shutdownServer() error = %v, want context deadline exceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdownServer did not time out")
	}

	// The abandoned handler must be unblocked and the listener must be closed
	// after the forced close.
	releaseHandler()
	select {
	case <-requestDone:
	case <-time.After(5 * time.Second):
		t.Fatal("abandoned request did not finish after handler release")
	}
	if conn, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		conn.Close()
		t.Error("listener is still accepting connections after forced shutdown")
	}
}

// TestShutdownServerReportsServeErrors covers the remaining shutdown paths:
// a clean http.ErrServerClosed result, a nil result, and an unexpected accept
// error from the serve goroutine.
func TestShutdownServerReportsServeErrors(t *testing.T) {
	serveFailure := errors.New("accept failed")

	tests := []struct {
		name     string
		serveErr error
		wantErr  string // substring; empty means nil error expected
	}{
		{name: "clean server closed", serveErr: http.ErrServerClosed},
		{name: "nil serve result", serveErr: nil},
		{name: "unexpected serve failure", serveErr: serveFailure, wantErr: "serve on test-addr: accept failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := &http.Server{Addr: "test-addr"}
			errCh := make(chan error, 1)
			errCh <- tt.serveErr

			err := shutdownServer(srv, errCh, time.Second)
			if tt.wantErr == "" {
				if err != nil {
					t.Errorf("shutdownServer() error = %v, want nil", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("shutdownServer() error = nil, want %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("shutdownServer() error = %v, want it to contain %q", err, tt.wantErr)
			}
			if !errors.Is(err, serveFailure) {
				t.Errorf("shutdownServer() error = %v, want it to wrap the serve error", err)
			}
		})
	}
}

// TestRunConfigErrors checks that run() fails fast with a clear, key-free error
// when configuration is missing or invalid, before binding any socket.
func TestRunConfigErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T)
		want  []string
	}{
		{
			name: "missing API key with legacy name present",
			setup: func(t *testing.T) {
				t.Setenv("API_KEY", "legacy-secret-key")
			},
			want: []string{"load config", "CALCULATOR_API_KEY", "backend/.env"},
		},
		{
			name: "invalid rate limit interval",
			setup: func(t *testing.T) {
				t.Setenv(config.EnvAPIKey, "run-secret-key-value")
				t.Setenv(config.EnvRateLimitInterval, "60") // missing unit
			},
			want: []string{"load config", "RATE_LIMIT_INTERVAL", "backend/.env"},
		},
		{
			name: "invalid rate limit requests",
			setup: func(t *testing.T) {
				t.Setenv(config.EnvAPIKey, "run-secret-key-value")
				t.Setenv(config.EnvRateLimitRequests, "0")
			},
			want: []string{"load config", "RATE_LIMIT_REQUESTS"},
		},
		{
			name: "invalid port",
			setup: func(t *testing.T) {
				t.Setenv(config.EnvAPIKey, "run-secret-key-value")
				t.Setenv(config.EnvPort, "0")
			},
			want: []string{"load config", "PORT"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearServerEnv(t)
			tt.setup(t)

			err := run()
			if err == nil {
				t.Fatal("run() error = nil, want configuration error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("run() error = %v, want it to mention %q", err, want)
				}
			}
			for _, secret := range []string{"run-secret-key-value", "legacy-secret-key"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("run() error leaked a key value: %v", err)
				}
			}
		})
	}
}

// TestRunListenFailure holds a wildcard listener on an ephemeral port, then
// asks run() to bind the same port. It must fail fast with an error naming the
// address, and must not leak the API key.
func TestRunListenFailure(t *testing.T) {
	holder, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("hold port: %v", err)
	}
	defer holder.Close()
	port := holder.Addr().(*net.TCPAddr).Port
	portString := strconv.Itoa(port)

	clearServerEnv(t)
	const key = "run-secret-key-value"
	t.Setenv(config.EnvAPIKey, key)
	t.Setenv(config.EnvPort, portString)

	// run() replaces the default logger before binding; restore it afterwards.
	previous := slog.Default()
	t.Cleanup(func() { slog.SetDefault(previous) })

	err = run()
	if err == nil {
		t.Fatal("run() error = nil, want bind error")
	}
	for _, want := range []string{"listen on :" + portString, "address already in use"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("run() error = %v, want it to mention %q", err, want)
		}
	}
	if strings.Contains(err.Error(), key) {
		t.Errorf("run() error leaked the API key: %v", err)
	}
}
