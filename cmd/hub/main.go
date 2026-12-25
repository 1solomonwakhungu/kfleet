// Command hub runs the kfleet hub server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/1solomonwakhungu/kfleet/internal/config"
	"github.com/1solomonwakhungu/kfleet/internal/demo"
	"github.com/1solomonwakhungu/kfleet/internal/hub/web"
	kfleetmcp "github.com/1solomonwakhungu/kfleet/internal/mcp"
	"github.com/1solomonwakhungu/kfleet/internal/server"
	"github.com/1solomonwakhungu/kfleet/internal/store"
	"github.com/1solomonwakhungu/kfleet/internal/version"
)

func main() {
	if code, handled := handleArguments(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}

	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := kfleetmcp.RunStdio(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "kfleet MCP server: %v\n", err)
			os.Exit(1)
		}
		return
	}

	os.Exit(runHub())
}

// runHub returns the exit code instead of exiting, so that the deferred store
// close always runs. An unclosed database leaves its -wal file behind.
func runHub() int {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load configuration", "error", err)
		return 1
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel(cfg.LogLevel),
	}))
	slog.SetDefault(logger)
	if web.Empty() {
		logger.Warn("embedded web UI is missing; run make web-build and rebuild the binary")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var st store.Store
	if cfg.DemoMode {
		st, err = demo.Open(ctx)
	} else {
		st, err = store.Open(cfg.DBPath)
	}
	if err != nil {
		logger.Error("failed to open cluster store", "error", err)
		return 1
	}
	defer func() {
		if err := st.Close(); err != nil {
			logger.Error("failed to close cluster store", "error", err)
		}
	}()

	if !cfg.DemoMode {
		if err := server.BootstrapAdmin(ctx, cfg, logger, st); err != nil {
			logger.Error("failed to bootstrap admin user", "error", err)
			return 1
		}
	}

	srv := server.New(cfg, logger, st)
	if disabled, err := server.RegistrationDisabled(ctx, st, cfg); err != nil {
		logger.Error("failed to read registration token setting", "error", err)
	} else if disabled {
		logger.Warn("agent registration is disabled; set KFLEET_REGISTRATION_TOKEN to enable it")
	}
	logger.Info("starting hub server", "version", version.String(), "address", cfg.ListenAddr, "demo_mode", cfg.DemoMode)
	if err := srv.Start(ctx); err != nil {
		logger.Error("hub server stopped with an error", "error", err)
		return 1
	}
	logger.Info("hub server stopped")
	return 0
}

func logLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
