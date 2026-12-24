// Command server starts the calculator HTTP API.
package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/munirkarsli/calculator/backend/internal/config"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

// run loads configuration, binds the listener, registers OS signal handling,
// and serves requests until a termination signal arrives or the server fails.
// The API key is never logged.
func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	// Register signal handling before binding so a signal arriving during
	// startup is queued for serve instead of terminating the process abruptly.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	// Bind before serving so a port conflict fails fast and the "listening"
	// log line is only emitted once the socket is open.
	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Addr(), err)
	}

	return serve(cfg, logger, ln, sigCh)
}
