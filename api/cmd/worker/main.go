// Command worker runs Edumart's background jobs.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/teamthy/edumart/api/internal/config"
	"github.com/teamthy/edumart/api/internal/jobs"
	"github.com/teamthy/edumart/api/internal/platform"
	"github.com/teamthy/edumart/api/internal/service"
	"github.com/teamthy/edumart/api/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	log := platform.NewLogger(cfg, "worker")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	flush, err := platform.SetupTelemetry(ctx, cfg, "edumart-worker")
	if err != nil {
		return err
	}
	defer flush(context.Background())

	st, err := store.Open(ctx, cfg.WorkerDatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer st.Close()

	client, err := jobs.NewClient(st.Pool(), func(ctx context.Context, limit int) (int, error) {
		return service.SubmitOverdue(ctx, st, limit)
	}, log)
	if err != nil {
		return err
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start queue: %w", err)
	}
	log.Info("worker started")

	<-ctx.Done()
	log.Info("shutting down", "timeout", cfg.ShutdownTimeout.String())
	// Stop taking new jobs and let running ones finish, up to the timeout.
	stopCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := client.Stop(stopCtx); err != nil {
		return fmt.Errorf("stop queue: %w", err)
	}
	log.Info("stopped")
	return nil
}
