// Package http is the transport: routing, middleware and thin handlers. It holds no rules.
package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/service"
)

type requestIDKey struct{}

// RequestID returns the id assigned to this request.
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// requestID assigns every request an id, reusing a sane one supplied by a proxy.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if !validRequestID(id) {
			var b [12]byte
			_, _ = rand.Read(b[:])
			id = hex.EncodeToString(b[:])
		}
		w.Header().Set("X-Request-Id", id)
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		// The service layer stamps audit entries with the same id.
		next.ServeHTTP(w, r.WithContext(service.WithRequestID(ctx, id)))
	})
}

func validRequestID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
		if !ok {
			return false
		}
	}
	return true
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// accessLog writes one structured line per request. It never logs headers, bodies or tokens.
func accessLog(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			level := slog.LevelInfo
			if sw.status >= 500 {
				level = slog.LevelError
			}
			attrs := []any{
				"request_id", RequestID(r.Context()), "method", r.Method, "route", route,
				"status", sw.status, "bytes", sw.bytes, "duration_ms", time.Since(start).Milliseconds(),
			}
			if id, ok := auth.FromContext(r.Context()); ok {
				attrs = append(attrs, "user_id", id.UserID.String())
			}
			log.Log(r.Context(), level, "request", attrs...)
		})
	}
}

// recoverer turns a panic into a 500 with the standard envelope and reports it.
func recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					return
				}
				log.ErrorContext(r.Context(), "panic", "request_id", RequestID(r.Context()),
					"panic", rec, "stack", string(debug.Stack()))
				if hub := sentry.CurrentHub(); hub.Client() != nil {
					hub.RecoverWithContext(r.Context(), rec)
				}
				writeError(w, r, &service.Error{Code: service.CodeInternal, Message: "Something went wrong on our side."})
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// secureHeaders sets the headers that apply to a JSON API.
func secureHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Cross-Origin-Resource-Policy", "same-site")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// addressSource says where a visitor's address may be read from.
type addressSource struct {
	trustProxy bool
	header     string
}

// clientIP is the address rate limits are keyed on. A header is believed only when the service
// is configured to: either one the platform's edge always writes itself, or X-Forwarded-For,
// and of that only the last entry, which is the one the proxy itself appended.
func clientIP(r *http.Request, from addressSource) string {
	if from.header != "" {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get(from.header))); ip != nil {
			return ip.String()
		}
	}
	if from.trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Limiter decides whether a caller may make another request in the current window.
type Limiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfter time.Duration, err error)
}

// addressCeiling is how many times the per-caller limit one address may send when its
// requests carry credentials. Students in a school or on a mobile network share an address,
// so their real limit is counted per student after the token is checked; the address is only
// a guard against floods of requests with made-up tokens.
const addressCeiling = 20

// rateLimitAddress runs before authentication. A request with no credentials is limited per
// client address. A request that carries credentials gets the much higher address ceiling
// here and its real limit from rateLimitCaller. That holds only where the credentials are
// checked: on a public route the header means nothing and must not buy a higher limit.
func rateLimitAddress(l Limiter, log *slog.Logger, secured map[string]access, perMinute int, from addressSource) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, limit := "ip:"+clientIP(r, from), perMinute
			_, checked := secured[r.Method+" "+chi.RouteContext(r.Context()).RoutePattern()]
			if checked && (r.Header.Get("Authorization") != "" || r.Header.Get("X-Guest-Token") != "") {
				key, limit = "ipc:"+clientIP(r, from), perMinute*addressCeiling
			}
			if allow(l, log, w, r, key, limit, time.Minute) {
				next.ServeHTTP(w, r)
			}
		})
	}
}

// rateLimitCaller runs after authentication and limits each signed-in student, or each trial
// guest, on their own. Requests with no verified caller were already limited by address.
func rateLimitCaller(l Limiter, log *slog.Logger, perMinute int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var key string
			if id, ok := auth.FromContext(r.Context()); ok {
				key = "user:" + id.UserID.String()
			} else if guest, ok := r.Context().Value(guestTokenKey{}).(string); ok {
				// The token is a secret, so only its hash is used as a key.
				sum := sha256.Sum256([]byte(guest))
				key = "guest:" + hex.EncodeToString(sum[:16])
			}
			if key == "" || allow(l, log, w, r, key, perMinute, time.Minute) {
				next.ServeHTTP(w, r)
			}
		})
	}
}

// rateLimitSource limits one route per sending address, on a counter of its own.
func rateLimitSource(l Limiter, log *slog.Logger, prefix string, limit int, window time.Duration, from addressSource) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allow(l, log, w, r, prefix+":"+clientIP(r, from), limit, window) {
				next.ServeHTTP(w, r)
			}
		})
	}
}

// rateLimitRoute gives one route a tighter limit per signed-in student, on top of the
// general one. It runs after authentication; other routes pass straight through.
func rateLimitRoute(l Limiter, log *slog.Logger, route, prefix string, perMinute int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method+" "+chi.RouteContext(r.Context()).RoutePattern() == route {
				if id, ok := auth.FromContext(r.Context()); ok && !allow(l, log, w, r, prefix+":"+id.UserID.String(), perMinute, time.Minute) {
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// allow counts the request and writes the refusal itself when the caller is over the limit.
// If the limiter fails the request is let through: an outage of Redis must not take the API
// down with it.
func allow(l Limiter, log *slog.Logger, w http.ResponseWriter, r *http.Request, key string, limit int, window time.Duration) bool {
	ok, retry, err := l.Allow(r.Context(), key, limit, window)
	if err != nil {
		log.WarnContext(r.Context(), "rate limiter unavailable; allowing request", "error", err)
		return true
	}
	if !ok {
		// Enough to tell one busy source from many when reading the logs. Neither an address nor a
		// student's ID is written down.
		sum := sha256.Sum256([]byte(key))
		kind, _, _ := strings.Cut(key, ":")
		log.InfoContext(r.Context(), "rate limited", "request_id", RequestID(r.Context()), "kind", kind, "source", hex.EncodeToString(sum[:4]))
		w.Header().Set("Retry-After", itoa(int(retry.Seconds())+1))
		writeError(w, r, &service.Error{Code: service.CodeRateLimited, Message: "Too many requests. Wait a moment and try again."})
	}
	return ok
}

func itoa(n int) string {
	if n <= 0 {
		return "1"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// TokenVerifier checks an access token.
type TokenVerifier interface {
	Verify(token string) (auth.Identity, error)
}

// authenticate enforces the spec's security requirement. An operation that requires a token
// is refused without a valid one; a public one never looks at the headers. Where the spec
// also allows a guest token, a request with no bearer token may carry one instead: it is
// passed on as-is and the practice service checks it against the database.
func authenticate(v TokenVerifier, secured map[string]access, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			need, ok := secured[r.Method+" "+chi.RouteContext(r.Context()).RoutePattern()]
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			token, hasBearer := auth.BearerToken(r.Header.Get("Authorization"))
			if !hasBearer {
				guest := r.Header.Get("X-Guest-Token")
				if need.guest && len(guest) >= 20 && len(guest) <= 100 {
					next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), guestTokenKey{}, guest)))
					return
				}
				w.Header().Set("WWW-Authenticate", "Bearer")
				writeError(w, r, &service.Error{Code: service.CodeUnauthenticated, Message: "Sign in to continue."})
				return
			}
			id, err := v.Verify(token)
			if err != nil {
				log.DebugContext(r.Context(), "token refused", "request_id", RequestID(r.Context()), "reason", err.Error())
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				writeError(w, r, &service.Error{Code: service.CodeUnauthenticated, Message: "Your session has expired. Sign in again."})
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
		})
	}
}
