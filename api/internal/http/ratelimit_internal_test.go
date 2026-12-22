package http

import (
	"context"
	"testing"
	"time"
)

func TestMemoryLimiter(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	l := NewMemoryLimiter()
	l.now = func() time.Time { return now }
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		if ok, _, _ := l.Allow(ctx, "a", 3, time.Minute); !ok {
			t.Fatalf("request %d refused", i)
		}
	}
	now = now.Add(20 * time.Second)
	ok, retry, err := l.Allow(ctx, "a", 3, time.Minute)
	if ok || err != nil || retry != 40*time.Second {
		t.Fatalf("fourth request: ok=%v retry=%v err=%v", ok, retry, err)
	}
	// Another caller has their own count.
	if ok, _, _ := l.Allow(ctx, "b", 3, time.Minute); !ok {
		t.Fatal("a second key was limited by the first")
	}
	// When the window ends the count starts again, and finished windows are cleared.
	now = now.Add(41 * time.Second)
	if ok, _, _ := l.Allow(ctx, "a", 3, time.Minute); !ok {
		t.Fatal("still limited after the window ended")
	}
	now = now.Add(2 * time.Minute)
	_, _, _ = l.Allow(ctx, "c", 3, time.Minute)
	if len(l.windows) != 1 {
		t.Fatalf("finished windows were kept: %d", len(l.windows))
	}
}
