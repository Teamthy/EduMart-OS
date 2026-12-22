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
	"github.com/teamthy/edumart/api/internal/platform"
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

	st, err := store.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer st.Close()

	redisOpts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(redisOpts)
	defer func() { _ = rdb.Close() }()

	verifier, err := auth.NewVerifier(ctx, auth.Options{
		JWKSURL: cfg.AuthJWKSURL, HMACSecret: cfg.AuthJWTSecret, Issuer: cfg.AuthIssuer, Audience: cfg.AuthAudience,
	})
	if err != nil {
		return err
	}

	profiles := service.NewProfiles(st)
	handler, err := edhttp.NewRouter(edhttp.Deps{
		Log:             log,
		Version:         cfg.Version,
		Catalogue:       service.NewCatalogue(st),
		Profiles:        profiles,
		Practice:        service.NewPractice(st, profiles),
		Media:           service.NewMedia(st, seeddata.FS),
		Verifier:        verifier,
		Limiter:         edhttp.NewRedisLimiter(rdb),
		AllowedOrigins:  cfg.AllowedOrigins,
		TrustProxy:      cfg.TrustProxy,
		RateLimitPerMin: cfg.RateLimitPerMin,
		HSTS:            cfg.IsProduction(),
		Readiness: []edhttp.ReadinessCheck{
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
			{Name: "redis", Check: func(ctx context.Context) error {
				ctx, cancel := context.WithTimeout(ctx, time.Second)
				defer cancel()
				return rdb.Ping(ctx).Err()
			}},
		},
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
