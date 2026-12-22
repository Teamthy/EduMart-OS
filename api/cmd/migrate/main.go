// Command migrate applies the schema and queue migrations, then exits. It runs as its own
// step before a release so that API replicas never race to change the schema.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/teamthy/edumart/api/internal/config"
	"github.com/teamthy/edumart/api/internal/jobs"
	"github.com/teamthy/edumart/api/internal/platform"
	"github.com/teamthy/edumart/api/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	log := platform.NewLogger(cfg, "migrate")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// Migrations need a direct connection for the same reason the worker does.
	st, err := store.Open(ctx, cfg.WorkerDatabaseURL, 2)
	if err != nil {
		return err
	}
	defer st.Close()

	applied, err := st.Migrate(ctx)
	if err != nil {
		return err
	}
	if err := jobs.MigrateQueue(ctx, st.Pool()); err != nil {
		return err
	}
	secured, err := st.EnableRLSEverywhere(ctx)
	if err != nil {
		return err
	}
	current, latest, err := st.SchemaStatus(ctx)
	if err != nil {
		return err
	}
	log.Info("migrations complete", "applied", applied, "tables_newly_secured", secured, "schema_version", current, "latest", latest)
	return nil
}
