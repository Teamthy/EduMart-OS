// Command api serves the Edumart HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/config"
	edhttp "github.com/teamthy/edumart/api/internal/http"
	"github.com/teamthy/edumart/api/internal/jobs"
	"github.com/teamthy/edumart/api/internal/paystack"
	"github.com/teamthy/edumart/api/internal/platform"
	"github.com/teamthy/edumart/api/internal/seed"
	"github.com/teamthy/edumart/api/internal/service"
	"github.com/teamthy/edumart/api/internal/store"
	seeddata "github.com/teamthy/edumart/api/seed"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	if err := cfg.ValidateAuth(); err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	log := platform.NewLogger(cfg, "api")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	flush, err := platform.SetupTelemetry(ctx, cfg, "edumart-api")
	if err != nil {
		return err
	}
	defer flush(context.Background())

	if cfg.PrepareOnStart {
		if err := prepare(ctx, cfg, log); err != nil {
			return fmt.Errorf("prepare on start: %w", err)
		}
	}

	st, err := store.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer st.Close()

	readiness := []edhttp.ReadinessCheck{
		{Name: "database", Check: func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			return st.Ping(ctx)
		}},
		{Name: "schema", Check: func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			current, latest, err := st.SchemaStatus(ctx)
			if err != nil {
				return err
			}
			if current != latest {
				return &edhttp.ReadinessError{Detail: fmt.Sprintf("schema is at version %d, this build expects %d", current, latest)}
			}
			return nil
		}},
	}

	// Request counts live in Redis so every instance shares them. A single-instance staging
	// copy may run without Redis and count in memory; configuration refuses that in production.
	var limiter edhttp.Limiter
	if cfg.RedisURL == "" {
		log.Warn("REDIS_URL is not set: counting requests in memory, which is only correct for one instance")
		limiter = edhttp.NewMemoryLimiter()
	} else {
		redisOpts, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			return fmt.Errorf("parse REDIS_URL: %w", err)
		}
		rdb := redis.NewClient(redisOpts)
		defer func() { _ = rdb.Close() }()
		limiter = edhttp.NewRedisLimiter(rdb)
		// Without Redis requests are let through uncounted, with an alert; students can carry on.
		readiness = append(readiness, edhttp.ReadinessCheck{Name: "redis", Optional: true, Check: func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			return rdb.Ping(ctx).Err()
		}})
	}

	verifier, err := auth.NewVerifier(ctx, auth.Options{
		JWKSURL: cfg.AuthJWKSURL, HMACSecret: cfg.AuthJWTSecret, Issuer: cfg.AuthIssuer, Audience: cfg.AuthAudience,
	})
	if err != nil {
		return err
	}

	if len(cfg.AdminUserIDs) > 0 {
		log.Info("bootstrap admins configured", "count", len(cfg.AdminUserIDs))
	}
	profileOpts := []service.ProfileOption{service.WithBootstrapAdmins(cfg.AdminUserIDs)}
	if cfg.DeletionEnabled() {
		profileOpts = append(profileOpts, service.WithSignInRemover(auth.NewAdmin(cfg.AuthAdminURL, cfg.AuthAdminKey, cfg.AuthJWTSecret)))
	} else {
		log.Warn("AUTH_ADMIN_KEY is not set: students cannot delete their accounts")
	}
	profiles := service.NewProfiles(st, profileOpts...)
	paymentsCfg := service.PaymentsConfig{}
	if cfg.PaymentsEnabled() {
		client, err := paystack.New(cfg.PaystackSecretKey, cfg.PaystackBaseURL)
		if err != nil {
			return err
		}
		paymentsCfg = service.PaymentsConfig{Client: client, SecretKey: cfg.PaystackSecretKey, CallbackURL: cfg.PaymentCallbackURL}
		log.Info("payments are on", "provider", "paystack")
	} else {
		log.Warn("PAYSTACK_SECRET_KEY is not set: payments are off; nothing can be bought and the webhook answers 503")
	}
	payments := service.NewPayments(st, profiles, log, paymentsCfg)
	admin := service.NewAdmin(st, profiles, cfg.AdminUserIDs)
	admin.UsePayments(payments)
	handler, err := edhttp.NewRouter(edhttp.Deps{
		Log:             log,
		Version:         cfg.Version,
		Catalogue:       service.NewCatalogue(st),
		Profiles:        profiles,
		Practice:        service.NewPractice(st, profiles),
		Mock:            service.NewMock(st, profiles),
		Progress:        service.NewProgress(st, profiles),
		Reports:         service.NewReports(st, profiles),
		Admin:           admin,
		Payments:        payments,
		Media:           service.NewMedia(st, seeddata.FS),
		Verifier:        verifier,
		Limiter:         limiter,
		AllowedOrigins:  cfg.AllowedOrigins,
		TrustProxy:      cfg.TrustProxy,
		ClientIPHeader:  cfg.ClientIPHeader,
		RateLimitPerMin: cfg.RateLimitPerMin,
		HSTS:            cfg.IsProduction(),
		Readiness:       readiness,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	log.Info("shutting down", "timeout", cfg.ShutdownTimeout.String())
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

// prepare does what the migrate and seed commands do, for a staging copy whose host has no
// release step. Both are safe to repeat on every start.
func prepare(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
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
	if _, err := st.EnableRLSEverywhere(ctx); err != nil {
		return err
	}
	res, err := seed.Run(ctx, st, seeddata.FS)
	if err != nil {
		return err
	}
	log.Info("prepared on start", "migrations_applied", applied, "sample_questions", res.Questions)
	return nil
}
