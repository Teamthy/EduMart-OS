// Package jobs runs background work on River, whose queue lives in Postgres.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// PurgeGuestSessionsArgs removes guest trial sessions that expired unclaimed, together with
// the practice attempt each one owned.
type PurgeGuestSessionsArgs struct{}

// Kind names the job in the queue.
func (PurgeGuestSessionsArgs) Kind() string { return "purge_guest_sessions" }

type purgeGuestSessionsWorker struct {
	river.WorkerDefaults[PurgeGuestSessionsArgs]
	pool *pgxpool.Pool
	log  *slog.Logger
}

func (w *purgeGuestSessionsWorker) Work(ctx context.Context, _ *river.Job[PurgeGuestSessionsArgs]) error {
	tag, err := w.pool.Exec(ctx, `DELETE FROM guest_sessions WHERE expires_at < now() AND claimed_by IS NULL`)
	if err != nil {
		return fmt.Errorf("purge guest sessions: %w", err)
	}
	w.log.InfoContext(ctx, "purged expired guest sessions", "removed", tag.RowsAffected())
	return nil
}

// MigrateQueue creates or upgrades River's own tables.
func MigrateQueue(ctx context.Context, pool *pgxpool.Pool) error {
	m, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("prepare queue migrations: %w", err)
	}
	if _, err := m.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("migrate queue: %w", err)
	}
	return nil
}

// NewClient builds the River client with every worker and schedule registered.
func NewClient(pool *pgxpool.Pool, log *slog.Logger) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	if err := river.AddWorkerSafely(workers, &purgeGuestSessionsWorker{pool: pool, log: log}); err != nil {
		return nil, fmt.Errorf("register worker: %w", err)
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  log,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers: workers,
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(
				river.PeriodicInterval(time.Hour),
				func() (river.JobArgs, *river.InsertOpts) { return PurgeGuestSessionsArgs{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true},
			),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create queue client: %w", err)
	}
	return client, nil
}
