package platform

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
)

func TestErrorsRaiseAlerts(t *testing.T) {
	sink := &sentry.MockTransport{}
	if err := sentry.Init(sentry.ClientOptions{Dsn: "https://key@alerts.test/1", Transport: sink}); err != nil {
		t.Fatal(err)
	}
	h := newAlerter(slog.NewTextHandler(io.Discard, nil))
	log := slog.New(h).With("service", "worker")

	log.Info("nothing to see")
	log.Warn("nothing yet")
	if n := len(sink.Events()); n != 0 {
		t.Fatalf("%d alerts for things that are not errors", n)
	}
	for range 50 {
		log.Error("background job failed", "job", "reconcile_payments", "user_id", "someone")
	}
	log.With("more", 1).Error("panic")
	events := sink.Events()
	if len(events) != 2 {
		t.Fatalf("want one alert for each of 2 problems, got %d", len(events))
	}
	got := events[0].Contexts["log"]
	if events[0].Message != "background job failed" || got["job"] != "reconcile_payments" || got["service"] != "worker" {
		t.Errorf("alert: %q %v", events[0].Message, got)
	}
	if _, ok := got["user_id"]; ok {
		t.Error("the alert says which student it was")
	}

	// The same problem later is news again.
	r := slog.NewRecord(time.Now().Add(2*alertEvery), slog.LevelError, "panic", 0)
	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if n := len(sink.Events()); n != 3 {
		t.Errorf("%d alerts, want 3", n)
	}
}
