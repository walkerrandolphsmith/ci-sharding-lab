// Command timing-api serves historic test timings and shard plans.
//
// Environment:
//
//	DATABASE_URL     Postgres connection string (required)
//	ADDR             listen address, default :8080
//	HISTORY_WINDOW   recent samples per file used for the median, default 5
//	EXPORT_RUNS      recent runs per project kept in a history export, default 30
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"ci-sharding-lab/timing-api/internal/api"
	"ci-sharding-lab/timing-api/internal/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("timing-api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	cfg := api.DefaultConfig
	cfg.Window = envInt("HISTORY_WINDOW", cfg.Window)
	cfg.ExportRuns = envInt("EXPORT_RUNS", cfg.ExportRuns)
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := store.OpenPostgres(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.New(db, cfg, log),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr, "window", cfg.Window)
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

func envInt(name string, fallback int) int {
	v, err := strconv.Atoi(os.Getenv(name))
	if err != nil || v < 1 {
		return fallback
	}
	return v
}
