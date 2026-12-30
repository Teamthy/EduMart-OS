// Package platform holds process-level plumbing: logging, tracing and error reporting.
package platform

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/getsentry/sentry-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"

	"github.com/teamthy/edumart/api/internal/config"
)

// NewLogger returns a JSON logger, or a readable one in development.
func NewLogger(cfg config.Config, service string) *slog.Logger {
	var h slog.Handler
	if cfg.Env == "development" {
		h = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})
	} else {
		h = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	if cfg.SentryDSN != "" {
		h = newAlerter(h)
	}
	return slog.New(h).With("service", service, "env", cfg.Env, "version", cfg.Version)
}

// SetupTelemetry starts tracing and error reporting when they are configured, and does nothing
// otherwise. The returned function flushes both and must be called before the process exits.
func SetupTelemetry(ctx context.Context, cfg config.Config, service string) (func(context.Context), error) {
	var flushers []func(context.Context)

	if cfg.SentryDSN != "" {
		if err := sentry.Init(sentry.ClientOptions{
			Dsn:         cfg.SentryDSN,
			Environment: cfg.Env,
			Release:     cfg.Version,
			ServerName:  service,
		}); err != nil {
			return nil, fmt.Errorf("start sentry: %w", err)
		}
		flushers = append(flushers, func(context.Context) { sentry.Flush(2 * time.Second) })
	}

	if cfg.OTLPEndpoint != "" {
		// The exporter reads OTEL_EXPORTER_OTLP_* itself, including headers.
		exp, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("start trace exporter: %w", err)
		}
		tp := sdktrace.NewTracerProvider(
			sdktrace.WithBatcher(exp),
			sdktrace.WithResource(resource.NewSchemaless(
				semconv.ServiceName(service),
				semconv.ServiceVersion(cfg.Version),
				semconv.DeploymentEnvironment(cfg.Env),
			)),
		)
		otel.SetTracerProvider(tp)
		flushers = append(flushers, func(ctx context.Context) { _ = tp.Shutdown(ctx) })
	}
	otel.SetTextMapPropagator(propagation.TraceContext{})

	return func(ctx context.Context) {
		for _, f := range flushers {
			f(ctx)
		}
	}, nil
}
