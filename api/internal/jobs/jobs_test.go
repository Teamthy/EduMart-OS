package jobs_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/teamthy/edumart/api/internal/jobs"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/testutil"
)

// The queue is real: River's tables are migrated, the client starts, and the scheduled job
// runs against the database and does its work.
func TestWorkerPurgesExpiredGuestSessions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	st, err := store.Open(ctx, testutil.Postgres(t), 8)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := jobs.MigrateQueue(ctx, st.Pool()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Pool().Exec(ctx, `
		INSERT INTO guest_sessions (token_hash, expires_at) VALUES
		  ('\x01', now() - interval '1 hour'),
		  ('\x02', now() + interval '1 hour')`); err != nil {
		t.Fatal(err)
	}

	var swept, reconciled atomic.Int32
	client, err := jobs.NewClient(st.Pool(), func(context.Context, int) (int, error) { swept.Add(1); return 0, nil },
		func(context.Context) ([]any, bool, error) { reconciled.Add(1); return nil, false, nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()
		if err := client.Stop(stopCtx); err != nil {
			t.Errorf("stop: %v", err)
		}
	}()

	deadline := time.Now().Add(30 * time.Second)
	for {
		var expired, live int
		if err := st.Pool().QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE expires_at < now()), count(*) FILTER (WHERE expires_at >= now())
			FROM guest_sessions`).Scan(&expired, &live); err != nil {
			t.Fatal(err)
		}
		if expired == 0 && swept.Load() > 0 && reconciled.Load() > 0 {
			if live != 1 {
				t.Fatalf("the job removed a session that had not expired (live=%d)", live)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("within 30 seconds: expired guest sessions left %d, overdue-mock sweeps run %d, payment reconciliations run %d", expired, swept.Load(), reconciled.Load())
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// A job that fails is an error in the log, which is what raises an alert.
func TestFailedJobIsReportedAsAnError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	st, err := store.Open(ctx, testutil.Postgres(t), 8)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := jobs.MigrateQueue(ctx, st.Pool()); err != nil {
		t.Fatal(err)
	}
	var out lockedBuffer
	client, err := jobs.NewClient(st.Pool(), func(context.Context, int) (int, error) { panic("broken") },
		func(context.Context) ([]any, bool, error) { return nil, false, errors.New("provider is down") },
		slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelError})))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.StopAndCancel(context.WithoutCancel(ctx)) }()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		log := out.String()
		if strings.Contains(log, "background job failed") && strings.Contains(log, "provider is down") && strings.Contains(log, "background job panicked") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("errors logged: %s", log)
		}
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}
