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
	"github.com/riverqueue/river/rivertype"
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

// SubmitOverdueMocksArgs closes mock exams whose time ran out without the student returning.
type SubmitOverdueMocksArgs struct{}

// Kind names the job in the queue.
func (SubmitOverdueMocksArgs) Kind() string { return "submit_overdue_mocks" }

// OverdueSubmitter scores and closes overdue mock exams, returning how many it closed.
type OverdueSubmitter func(ctx context.Context, limit int) (int, error)

type submitOverdueMocksWorker struct {
	river.WorkerDefaults[SubmitOverdueMocksArgs]
	submit OverdueSubmitter
	log    *slog.Logger
}

func (w *submitOverdueMocksWorker) Work(ctx context.Context, _ *river.Job[SubmitOverdueMocksArgs]) error {
	n, err := w.submit(ctx, 500)
	if err != nil {
		return fmt.Errorf("submit overdue mock exams: %w", err)
	}
	if n > 0 {
		w.log.InfoContext(ctx, "submitted overdue mock exams", "closed", n)
	}
	return nil
}

// ReconcilePaymentsArgs asks the payment provider about payments whose webhook never came.
type ReconcilePaymentsArgs struct{}

// Kind names the job in the queue.
func (ReconcilePaymentsArgs) Kind() string { return "reconcile_payments" }

// PaymentReconciler settles pending payments by asking the provider, and reports what it did
// as log attributes. It does nothing where payments are switched off.
type PaymentReconciler func(ctx context.Context) (summary []any, changed bool, err error)

type reconcilePaymentsWorker struct {
	river.WorkerDefaults[ReconcilePaymentsArgs]
	reconcile PaymentReconciler
	log       *slog.Logger
}

// Timeout bounds one run: a batch asks the provider about each payment in turn.
func (w *reconcilePaymentsWorker) Timeout(*river.Job[ReconcilePaymentsArgs]) time.Duration {
	return 4 * time.Minute
}

func (w *reconcilePaymentsWorker) Work(ctx context.Context, _ *river.Job[ReconcilePaymentsArgs]) error {
	summary, changed, err := w.reconcile(ctx)
	if err != nil {
		return fmt.Errorf("reconcile payments: %w", err)
	}
	if changed {
		w.log.InfoContext(ctx, "reconciled payments", summary...)
	}
	return nil
}

// errorHandler reports a failed job as an error. The job is still retried as usual.
type errorHandler struct{ log *slog.Logger }

func (h errorHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	h.log.ErrorContext(ctx, "background job failed", "job", job.Kind, "attempt", job.Attempt, "error", err.Error())
	return nil
}

func (h errorHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, panicked any, trace string) *river.ErrorHandlerResult {
	h.log.ErrorContext(ctx, "background job panicked", "job", job.Kind, "attempt", job.Attempt, "panic", panicked, "stack", trace)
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
func NewClient(pool *pgxpool.Pool, submitOverdue OverdueSubmitter, reconcile PaymentReconciler, log *slog.Logger) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	if err := river.AddWorkerSafely(workers, &purgeGuestSessionsWorker{pool: pool, log: log}); err != nil {
		return nil, fmt.Errorf("register worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &submitOverdueMocksWorker{submit: submitOverdue, log: log}); err != nil {
		return nil, fmt.Errorf("register worker: %w", err)
	}
	if err := river.AddWorkerSafely(workers, &reconcilePaymentsWorker{reconcile: reconcile, log: log}); err != nil {
		return nil, fmt.Errorf("register worker: %w", err)
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:  log,
		Queues:  map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers: workers,
		// River itself reports a failed job as ordinary information.
		ErrorHandler: errorHandler{log: log},
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(
				river.PeriodicInterval(time.Hour),
				func() (river.JobArgs, *river.InsertOpts) { return PurgeGuestSessionsArgs{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true},
			),
			river.NewPeriodicJob(
				river.PeriodicInterval(time.Minute),
				func() (river.JobArgs, *river.InsertOpts) { return SubmitOverdueMocksArgs{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true},
			),
			river.NewPeriodicJob(
				river.PeriodicInterval(5*time.Minute),
				func() (river.JobArgs, *river.InsertOpts) { return ReconcilePaymentsArgs{}, nil },
				&river.PeriodicJobOpts{RunOnStart: true},
			),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create queue client: %w", err)
	}
	return client, nil
}
