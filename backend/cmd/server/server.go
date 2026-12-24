package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/config"
	"github.com/munirkarsli/calculator/backend/internal/httpapi"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
	"github.com/munirkarsli/calculator/backend/internal/resultcache"
)

// shutdownTimeout bounds how long in-flight requests may take to finish after
// a termination signal.
const shutdownTimeout = 10 * time.Second

// newServer builds the HTTP server for cfg: the router with the configured API
// key, per-client-IP rate limiter, in-memory result cache (fixed 5-minute TTL),
// CORS origins, and logger, plus the production read/write/idle timeouts.
func newServer(cfg config.Config, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr: cfg.Addr(),
		Handler: httpapi.NewRouter(httpapi.Options{
			APIKey:         cfg.APIKey,
			Limiter:        ratelimit.New(cfg.RateLimitRequests, cfg.RateLimitInterval),
			Cache:          resultcache.New(resultcache.DefaultTTL),
			AllowedOrigins: cfg.CORSAllowedOrigins,
			Logger:         logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// serve starts a server built for cfg on ln and blocks until sigCh receives a
// termination signal or the server fails.
//
// On a signal it stops relaying signals to sigCh (so a second signal takes the
// default action and can terminate a hung process immediately), gracefully
// drains in-flight requests within shutdownTimeout, and returns nil once
// shutdown completes. The listener must already be bound; run logs the
// listening address here, after the socket is open.
func serve(cfg config.Config, logger *slog.Logger, ln net.Listener, sigCh chan os.Signal) error {
	srv := newServer(cfg, logger)

	logger.Info("server listening",
		"addr", ln.Addr().String(),
		"rate_limit_requests", cfg.RateLimitRequests,
		"rate_limit_interval", cfg.RateLimitInterval.String(),
		"cors_allowed_origins", cfg.CORSAllowedOrigins,
	)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve on %s: %w", cfg.Addr(), err)
		}
		return nil
	case sig := <-sigCh:
		// Restore default signal handling so a second signal terminates the
		// process immediately if graceful shutdown hangs.
		signal.Stop(sigCh)
		logger.Info("shutdown signal received", "signal", sig.String())
	}

	if err := shutdownServer(srv, errCh, shutdownTimeout); err != nil {
		return err
	}
	logger.Info("server stopped")
	return nil
}

// shutdownServer gracefully stops srv, waiting at most timeout for active
// requests to finish, and then reports any error from the serve goroutine. The
// errCh channel must be the one fed by the goroutine running srv.Serve. If the
// graceful timeout elapses, the server is forcibly closed and the timeout
// error is returned.
func shutdownServer(srv *http.Server, errCh <-chan error, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve on %s: %w", srv.Addr, err)
	}
	return nil
}
