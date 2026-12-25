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
	"github.com/teamthy/edumart/api/internal/paystack"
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

	paymentsCfg, err := paymentsConfig(cfg)
	if err != nil {
		return err
	}
	if paymentsCfg.Client == nil {
		log.Warn("PAYSTACK_SECRET_KEY is not set: payments are off and there is nothing to reconcile")
	}
	payments := service.NewPayments(st, nil, log, paymentsCfg)
	client, err := jobs.NewClient(st.Pool(), func(ctx context.Context, limit int) (int, error) {
		return service.SubmitOverdue(ctx, st, limit)
	}, func(ctx context.Context) ([]any, bool, error) {
		r, err := payments.Reconcile(ctx, service.MaxReconcileBatch)
		return []any{"checked", r.Checked, "succeeded", r.Succeeded, "failed", r.Failed, "abandoned", r.Abandoned, "errors", r.Errors},
			r.Succeeded+r.Failed+r.Abandoned+r.Errors > 0, err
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

// paymentsConfig builds the payment provider's client, or none when no key is set.
func paymentsConfig(cfg config.Config) (service.PaymentsConfig, error) {
	if !cfg.PaymentsEnabled() {
		return service.PaymentsConfig{}, nil
	}
	client, err := paystack.New(cfg.PaystackSecretKey, cfg.PaystackBaseURL)
	if err != nil {
		return service.PaymentsConfig{}, err
	}
	return service.PaymentsConfig{Client: client, SecretKey: cfg.PaystackSecretKey, CallbackURL: cfg.PaymentCallbackURL}, nil
}
