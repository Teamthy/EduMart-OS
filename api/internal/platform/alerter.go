package platform

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
)

// alertEvery is how often one message may raise an alert. A broken dependency can log the same
// error on every request; one alert says as much as ten thousand.
const alertEvery = 5 * time.Minute

// alerter is a log handler that also sends every error to Sentry, so whatever is logged as an
// error reaches the owner without each place having to remember to. Only the message and the
// attributes given to that log line are sent.
type alerter struct {
	slog.Handler
	attrs []slog.Attr
	sent  *sentLog
}

type sentLog struct {
	mu   sync.Mutex
	last map[string]time.Time
}

func newAlerter(next slog.Handler) *alerter {
	return &alerter{Handler: next, sent: &sentLog{last: map[string]time.Time{}}}
}

func (a *alerter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &alerter{Handler: a.Handler.WithAttrs(attrs), attrs: append(append([]slog.Attr{}, a.attrs...), attrs...), sent: a.sent}
}

func (a *alerter) WithGroup(name string) slog.Handler {
	return &alerter{Handler: a.Handler.WithGroup(name), attrs: a.attrs, sent: a.sent}
}

func (a *alerter) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError && a.sent.due(r.Message, r.Time) {
		event := sentry.NewEvent()
		event.Level = sentry.LevelError
		event.Message = r.Message
		// One problem is one issue, however its details differ from time to time.
		event.Fingerprint = []string{r.Message}
		details := sentry.Context{}
		add := func(at slog.Attr) bool {
			// "user_id" is in the server's own log, where it belongs.
			if at.Key != "user_id" {
				details[at.Key] = at.Value.String()
			}
			return true
		}
		for _, at := range a.attrs {
			add(at)
		}
		r.Attrs(add)
		event.Contexts["log"] = details
		sentry.CaptureEvent(event)
	}
	return a.Handler.Handle(ctx, r)
}

func (s *sentLog) due(message string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if last, ok := s.last[message]; ok && now.Sub(last) < alertEvery {
		return false
	}
	s.last[message] = now
	return true
}
