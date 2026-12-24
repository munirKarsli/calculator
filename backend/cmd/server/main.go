// Command server starts the calculator HTTP API.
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
	"syscall"
	"time"

	"github.com/munirkarsli/calculator/backend/internal/config"
	"github.com/munirkarsli/calculator/backend/internal/httpapi"
	"github.com/munirkarsli/calculator/backend/internal/ratelimit"
)

// shutdownTimeout bounds how long in-flight requests may take to finish after
// a termination signal.
const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

// run loads configuration, wires dependencies, serves requests until SIGINT
// or SIGTERM, and shuts the HTTP server down gracefully. The API key is never
// logged.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	router := httpapi.NewRouter(httpapi.Options{
		APIKey:         cfg.APIKey,
		Limiter:        ratelimit.New(cfg.RateLimitRequests, cfg.RateLimitInterval),
		AllowedOrigins: cfg.CORSAllowedOrigins,
		Logger:         logger,
	})

	srv := &http.Server{
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Bind before starting the serve goroutine so a port conflict fails fast
	// and the "listening" log line is only emitted once the socket is open.
	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Addr(), err)
	}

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

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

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

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		_ = srv.Close()
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve on %s: %w", cfg.Addr(), err)
	}

	logger.Info("server stopped")
	return nil
}
