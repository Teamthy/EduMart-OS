package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	nethttpmw "github.com/oapi-codegen/nethttp-middleware"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// Deps is everything the router needs. Each dependency is an interface defined in this package.
type Deps struct {
	Log             *slog.Logger
	Version         string
	Catalogue       CatalogueService
	Profiles        ProfileService
	Practice        PracticeService
	Mock            MockService
	Progress        ProgressService
	Reports         ReportService
	Admin           AdminService
	Payments        PaymentService
	Media           MediaService
	Verifier        TokenVerifier
	Limiter         Limiter
	Readiness       []ReadinessCheck
	AllowedOrigins  []string
	TrustProxy      bool
	ClientIPHeader  string
	RateLimitPerMin int
	// WebhookPerMin and CheckoutPerMin are the two routes with limits of their own. Zero
	// means the default.
	WebhookPerMin  int
	CheckoutPerMin int
	HSTS           bool
}

// maxBodyBytes bounds every request body but one. maxImportBodyBytes is for the question
// import, whose JSON body carries the text of a file of up to 2 MB: escaping line breaks and
// quotation marks can double that, so the body is allowed 5 MB and the schema's maxLength
// holds the file itself to 2 MB. Any signed-in person can make the API read such a body before
// their role is checked, so the route has a low limit of its own.
const (
	maxBodyBytes       = 1 << 20
	maxImportBodyBytes = 5 << 20
	importPath         = "/v1/admin/imports"
	importsPerMinute   = 20

	guestSessionRoute      = "POST /v1/guest-sessions"
	guestSessionsPerMinute = 40
	guestSessionsPerDay    = 300
)

// NewRouter builds the whole HTTP surface from the OpenAPI document: routes come from the
// generated code, request validation and the auth requirement come from the spec itself.
func NewRouter(d Deps) (http.Handler, error) {
	spec, err := api.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load embedded openapi spec: %w", err)
	}
	// The server list is documentation; validating the Host header against it would break
	// every deployment.
	spec.Servers = nil
	secured := securedOperations(spec)

	h := &handlers{version: d.Version, catalogue: d.Catalogue, profiles: d.Profiles, practice: d.Practice, mock: d.Mock, progress: d.Progress, reports: d.Reports, admin: d.Admin, payments: d.Payments, media: d.Media, checks: d.Readiness}
	strict := api.NewStrictHandlerWithOptions(h, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, _ error) {
			writeError(w, r, &service.Error{Code: service.CodeBadRequest, Message: "The request could not be read."})
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			var se *service.Error
			if !errors.As(err, &se) {
				d.Log.ErrorContext(r.Context(), "request failed", "request_id", RequestID(r.Context()), "error", err.Error())
			} else if se.Code == service.CodeDeletionUnavailable {
				// The student is told to try again; the reason is only here.
				d.Log.ErrorContext(r.Context(), "account deletion failed", "request_id", RequestID(r.Context()), "error", err.Error())
			}
			writeError(w, r, err)
		},
	})

	validator := nethttpmw.OapiRequestValidatorWithOptions(spec, &nethttpmw.Options{
		Options: openapi3filter.Options{
			// Authentication is enforced by our own middleware, which runs first.
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ nethttpmw.ErrorHandlerOpts) {
			writeError(w, r, &service.Error{Code: service.CodeValidation, Message: validationMessage(err)})
		},
	})

	r := chi.NewRouter()
	r.Use(requestID)
	r.Use(recoverer(d.Log))
	r.Use(accessLog(d.Log))
	r.Use(secureHeaders(d.HSTS))
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   d.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type", "If-None-Match", "Idempotency-Key", "X-Request-Id", "X-Guest-Token"},
		ExposedHeaders:   []string{"ETag", "X-Request-Id", "Retry-After"},
		AllowCredentials: false,
		MaxAge:           600,
	}))
	r.Use(chimw.Compress(5, "application/json"))
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			limit := int64(maxBodyBytes)
			if req.Method == http.MethodPost && req.URL.Path == importPath {
				limit = maxImportBodyBytes
			}
			req.Body = http.MaxBytesReader(w, req.Body, limit)
			next.ServeHTTP(w, req)
		})
	})
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		writeError(w, req, service.NotFound("That address"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		writeError(w, req, &service.Error{Code: service.CodeBadRequest, Message: "That method is not supported here."})
	})

	// Per-route middleware. The generated wrapper applies these last-to-first, so the order a
	// request sees is: limit by address, authenticate, limit by caller, validate.
	if d.WebhookPerMin < 1 {
		d.WebhookPerMin = DefaultWebhookPerMin
	}
	if d.CheckoutPerMin < 1 {
		d.CheckoutPerMin = DefaultCheckoutPerMin
	}
	routeMW := []api.MiddlewareFunc{
		validator,
		captureRawBody,
		rateLimitRoute(d.Limiter, d.Log, checkoutRoute, "pay", d.CheckoutPerMin),
		rateLimitRoute(d.Limiter, d.Log, "POST "+importPath, "import", importsPerMinute),
		rateLimitCaller(d.Limiter, d.Log, d.RateLimitPerMin),
		authenticate(d.Verifier, secured, d.Log),
		func(next http.Handler) http.Handler {
			from := addressSource{trustProxy: d.TrustProxy, header: d.ClientIPHeader}
			limited := rateLimitAddress(d.Limiter, d.Log, secured, d.RateLimitPerMin, from)(next)
			webhook := rateLimitSource(d.Limiter, d.Log, "wh", d.WebhookPerMin, time.Minute, from)(next)
			// Each guest session is a free set with its answers, so opening them is held well
			// below the general limit. Both numbers leave room for a class on one connection.
			guest := rateLimitSource(d.Limiter, d.Log, "guest-minute", guestSessionsPerMinute, time.Minute, from)(
				rateLimitSource(d.Limiter, d.Log, "guest-day", guestSessionsPerDay, 24*time.Hour, from)(limited))
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch {
				case !strings.HasPrefix(req.URL.Path, "/v1/"):
					// Probes are called by the platform every few seconds and must never be limited.
					next.ServeHTTP(w, req)
				case req.Method+" "+chi.RouteContext(req.Context()).RoutePattern() == webhookRoute:
					// The provider's events have their own allowance, counted per sending
					// address and apart from everyone else's requests.
					webhook.ServeHTTP(w, req)
				case req.Method+" "+chi.RouteContext(req.Context()).RoutePattern() == guestSessionRoute:
					guest.ServeHTTP(w, req)
				default:
					limited.ServeHTTP(w, req)
				}
			})
		},
	}
	api.HandlerWithOptions(strict, api.ChiServerOptions{
		BaseRouter:  r,
		Middlewares: routeMW,
		ErrorHandlerFunc: func(w http.ResponseWriter, req *http.Request, _ error) {
			writeError(w, req, &service.Error{Code: service.CodeBadRequest, Message: "The request could not be read."})
		},
	})

	return otelhttp.NewHandler(r, "http.server", otelhttp.WithSpanNameFormatter(func(_ string, req *http.Request) string {
		return req.Method + " " + req.URL.Path
	})), nil
}

// access is what an operation's security requirement allows.
type access struct {
	bearer bool // a signed-in student
	guest  bool // a guest trial token, as an alternative
}

// securedOperations maps "METHOD /path" to what each operation requires. An operation
// inherits the document's security unless it declares its own; one with no requirement is
// public and absent from the map.
func securedOperations(spec *openapi3.T) map[string]access {
	out := map[string]access{}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			req := spec.Security
			if op.Security != nil {
				req = *op.Security
			}
			var a access
			for _, alternative := range req {
				if _, ok := alternative["bearerAuth"]; ok {
					a.bearer = true
				}
				if _, ok := alternative["guestToken"]; ok {
					a.guest = true
				}
			}
			if a.bearer || a.guest {
				out[method+" "+path] = a
			}
		}
	}
	return out
}

// validationMessage keeps the first line of the validator's explanation, which names the
// field and the rule, and drops the schema dump that follows it.
func validationMessage(err error) string {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return msg
}
