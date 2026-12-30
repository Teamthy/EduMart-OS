package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/teamthy/edumart/api/internal/auth"
	edhttp "github.com/teamthy/edumart/api/internal/http"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/seed"
	"github.com/teamthy/edumart/api/internal/service"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/testutil"
	seeddata "github.com/teamthy/edumart/api/seed"
)

const (
	testSecret = "test-secret-test-secret-test-secret-0123"
	testIssuer = "http://auth.test/auth/v1"
	webOrigin  = "https://app.edumart.test"
)

// env is the real service wired to a real database and a real Redis.
type env struct {
	t      *testing.T
	st     *store.Store
	rdb    *redis.Client
	server *httptest.Server
	spec   *openapi3.T
	router routers.Router
	// verifier and rateLimit let a test rebuild the server with another payment set-up.
	// payments is the service behind the running server, for the work the worker does.
	verifier  edhttp.TokenVerifier
	rateLimit int
	payments  *service.Payments
	// checkoutPerMin is the per-student limit on opening top-ups; zero is the default of 10.
	checkoutPerMin int
	// signIns stands for the auth service's admin API; nil is a deployment without its key.
	signIns service.SignInRemover
}

func newEnv(t *testing.T, rateLimit int) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, testutil.Postgres(t), 8)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if _, err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Run(ctx, st, seeddata.FS); err != nil {
		t.Fatal(err)
	}
	// The pricing as shipped gives 20 free practice questions a day and one free mock exam.
	// Most of these suites start far more than that for one student, to test other things.
	// The allowance is data, so this environment's is simply a generous one; the code under
	// test is the same and has no test mode. limits_test.go and payments_test.go call
	// shippedPricing to put the real numbers back and test them.
	if _, err := st.Pool().Exec(ctx, `UPDATE pricing SET free_questions_per_day = 100000, free_mock_exams = 100000`); err != nil {
		t.Fatal(err)
	}
	opts, err := redis.ParseURL(testutil.Redis(t))
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })

	verifier, err := auth.NewVerifier(ctx, auth.Options{HMACSecret: testSecret, Issuer: testIssuer, Audience: "authenticated"})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, rdb: rdb, verifier: verifier, rateLimit: rateLimit}
	e.server = httptest.NewServer(e.handler(verifier, rateLimit))
	t.Cleanup(e.server.Close)

	e.spec, err = api.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	e.spec.Servers = nil
	if err := e.spec.Validate(ctx); err != nil {
		t.Fatalf("openapi.yaml is not a valid OpenAPI document: %v", err)
	}
	e.router, err = gorillamux.NewRouter(e.spec)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// bootstrapAdminID is the one account the test configuration names as an admin, the way
// ADMIN_USER_IDS does in a deployment.
var bootstrapAdminID = uuid.MustParse("0b0b0b0b-0000-4000-8000-0000000000ad")

// shippedPricing gives the pricing row the free allowance the migration ships it with.
func (e *env) shippedPricing() {
	e.t.Helper()
	if _, err := e.st.Pool().Exec(context.Background(), `UPDATE pricing SET free_questions_per_day = 20, free_mock_exams = 1`); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) handler(v edhttp.TokenVerifier, rateLimit int) http.Handler {
	return e.handlerWith(v, rateLimit, slog.New(slog.NewTextHandler(io.Discard, nil)), service.PaymentsConfig{})
}

// handlerWith builds the service with a chosen logger and payment set-up. The zero
// PaymentsConfig is a deployment with no payment key.
func (e *env) handlerWith(v edhttp.TokenVerifier, rateLimit int, log *slog.Logger, pay service.PaymentsConfig) http.Handler {
	admins := []uuid.UUID{bootstrapAdminID}
	opts := []service.ProfileOption{service.WithBootstrapAdmins(admins)}
	if e.signIns != nil {
		opts = append(opts, service.WithSignInRemover(e.signIns))
	}
	profiles := service.NewProfiles(e.st, opts...)
	payments := service.NewPayments(e.st, profiles, log, pay)
	admin := service.NewAdmin(e.st, profiles, admins)
	admin.UsePayments(payments)
	e.payments = payments
	h, err := edhttp.NewRouter(edhttp.Deps{
		Log:             log,
		Payments:        payments,
		Version:         "test",
		Catalogue:       service.NewCatalogue(e.st),
		Profiles:        profiles,
		Practice:        service.NewPractice(e.st, profiles),
		Mock:            service.NewMock(e.st, profiles),
		Progress:        service.NewProgress(e.st, profiles),
		Reports:         service.NewReports(e.st, profiles),
		Admin:           admin,
		Media:           service.NewMedia(e.st, seeddata.FS),
		Verifier:        v,
		Limiter:         edhttp.NewRedisLimiter(e.rdb),
		AllowedOrigins:  []string{webOrigin},
		RateLimitPerMin: rateLimit,
		CheckoutPerMin:  e.checkoutPerMin,
		Readiness: []edhttp.ReadinessCheck{
			{Name: "database", Check: e.st.Ping},
			{Name: "redis", Check: func(ctx context.Context) error { return e.rdb.Ping(ctx).Err() }},
		},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

func token(t *testing.T, user uuid.UUID, mutate func(jwt.MapClaims)) string {
	t.Helper()
	c := jwt.MapClaims{
		"sub": user.String(), "aud": "authenticated", "iss": testIssuer,
		"exp": time.Now().Add(time.Hour).Unix(), "email": "student@example.com",
		"user_metadata": map[string]any{"first_name": "Chidi"},
	}
	if mutate != nil {
		mutate(c)
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (r response) decode(t *testing.T, into any) {
	t.Helper()
	if err := json.Unmarshal(r.body, into); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (r response) errorCode(t *testing.T) string {
	t.Helper()
	var e api.ErrorResponse
	r.decode(t, &e)
	if e.Error.RequestId == "" || e.Error.Message == "" {
		t.Fatalf("error envelope is missing its message or request id: %s", r.body)
	}
	return string(e.Error.Code)
}

// call makes a request and checks the response against openapi.yaml: the status must be one
// the operation documents and the body must match that response's schema. Every test goes
// through here, so the service cannot return a shape the contract does not describe.
func (e *env) call(method, path string, body any, headers map[string]string) response {
	e.t.Helper()
	var reader io.Reader
	var raw []byte
	if body != nil {
		switch b := body.(type) {
		case string:
			raw = []byte(b)
		default:
			var err error
			if raw, err = json.Marshal(b); err != nil {
				e.t.Fatal(err)
			}
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	out := response{status: res.StatusCode, header: res.Header}
	if out.body, err = io.ReadAll(res.Body); err != nil {
		e.t.Fatal(err)
	}

	route, params, err := e.router.FindRoute(req)
	if err != nil {
		// Not a documented route: the only acceptable answers are the envelope's 404 and 400,
		// or a CORS preflight, which the CORS middleware answers by itself.
		if method == http.MethodOptions {
			return out
		}
		if out.status != http.StatusNotFound && out.status != http.StatusBadRequest {
			e.t.Fatalf("%s %s is not in the spec but answered %d", method, path, out.status)
		}
		return out
	}
	err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request: req, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		},
		Status:  out.status,
		Header:  out.header,
		Body:    io.NopCloser(bytes.NewReader(out.body)),
		Options: &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		e.t.Fatalf("%s %s: response does not match openapi.yaml: %v\nbody: %s", method, path, err, out.body)
	}
	return out
}

func bearer(tok string) map[string]string { return map[string]string{"Authorization": "Bearer " + tok} }

func TestAPI(t *testing.T) {
	e := newEnv(t, 10_000)

	t.Run("probes", func(t *testing.T) {
		if r := e.call("GET", "/healthz", nil, nil); r.status != 200 {
			t.Fatalf("healthz: %d", r.status)
		}
		r := e.call("GET", "/readyz", nil, nil)
		var ready api.Readiness
		r.decode(t, &ready)
		if r.status != 200 || ready.Status != api.ReadinessStatusOk || len(ready.Checks) != 2 {
			t.Fatalf("readyz: %d %s", r.status, r.body)
		}
	})

	t.Run("security headers and request id", func(t *testing.T) {
		r := e.call("GET", "/v1/exams", nil, nil)
		for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Content-Security-Policy", "X-Request-Id"} {
			if r.header.Get(h) == "" {
				t.Errorf("missing %s", h)
			}
		}
	})

	t.Run("CORS allows the web origin only", func(t *testing.T) {
		pre := func(origin string) response {
			return e.call("OPTIONS", "/v1/me", nil, map[string]string{
				"Origin": origin, "Access-Control-Request-Method": "PATCH", "Access-Control-Request-Headers": "authorization,content-type",
			})
		}
		if got := pre(webOrigin).header.Get("Access-Control-Allow-Origin"); got != webOrigin {
			t.Errorf("web origin not allowed: %q", got)
		}
		if got := pre("https://evil.example").header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("another origin was allowed: %q", got)
		}
	})

	t.Run("catalogue", func(t *testing.T) {
		r := e.call("GET", "/v1/exams", nil, nil)
		var exams api.ExamList
		r.decode(t, &exams)
		if r.status != 200 || len(exams.Data) != 2 || exams.Data[0].Code != "utme" || exams.Data[1].Code != "wassce" {
			t.Fatalf("exams: %d %s", r.status, r.body)
		}
		tag := r.header.Get("ETag")
		if tag == "" {
			t.Fatal("no ETag on the exam list")
		}
		if again := e.call("GET", "/v1/exams", nil, map[string]string{"If-None-Match": tag}); again.status != 304 || len(again.body) != 0 {
			t.Fatalf("conditional request: %d with %d bytes", again.status, len(again.body))
		}

		r = e.call("GET", "/v1/exams/utme/subjects", nil, nil)
		var utme api.ExamSubjectList
		r.decode(t, &utme)
		if len(utme.Data) != 25 {
			t.Fatalf("UTME lists %d subjects, want 25", len(utme.Data))
		}
		if first := utme.Data[0]; first.Name != "Use of English" || !first.IsCompulsory || first.PublishedQuestions != 10 {
			t.Fatalf("first UTME subject: %+v", first)
		}
		var arabic *api.ExamSubject
		for i := range utme.Data {
			if utme.Data[i].Slug == "arabic" {
				arabic = &utme.Data[i]
			}
		}
		if arabic == nil || arabic.Dir != api.Rtl || arabic.Lang != "ar" {
			t.Fatalf("arabic should be right-to-left: %+v", arabic)
		}

		r = e.call("GET", "/v1/exams/wassce/subjects", nil, nil)
		var wassce api.ExamSubjectList
		r.decode(t, &wassce)
		if len(wassce.Data) != 77 {
			t.Fatalf("WASSCE lists %d subjects, want 77", len(wassce.Data))
		}

		r = e.call("GET", "/v1/exams/utme/subjects/english-language", nil, nil)
		var eng api.ExamSubjectDetail
		r.decode(t, &eng)
		if eng.Subject.Name != "Use of English" || len(eng.Topics) < 4 || eng.Format == nil {
			t.Fatalf("english detail: %s", r.body)
		}
		if eng.Format.QuestionCount != 60 || eng.Format.DurationSeconds != 7200 || eng.Format.DurationScope != api.ExamFormatDurationScopeSitting || eng.Format.Verified {
			t.Fatalf("UTME English format: %+v", eng.Format)
		}
		total := 0
		for _, tp := range eng.Topics {
			total += tp.PublishedQuestions
		}
		if total != 10 {
			t.Fatalf("topic counts add up to %d, want 10", total)
		}

		r = e.call("GET", "/v1/exams/wassce/subjects/mathematics", nil, nil)
		var maths api.ExamSubjectDetail
		r.decode(t, &maths)
		if maths.Subject.Name != "General Mathematics" || maths.Format == nil || maths.Format.DurationSeconds != 5400 || maths.Format.DurationScope != api.ExamFormatDurationScopePaper {
			t.Fatalf("WASSCE maths: %s", r.body)
		}
		// A subject with no format of its own falls back to the exam-wide default.
		r = e.call("GET", "/v1/exams/wassce/subjects/yoruba", nil, nil)
		var yoruba api.ExamSubjectDetail
		r.decode(t, &yoruba)
		if yoruba.Format == nil || yoruba.Format.QuestionCount != 50 || yoruba.Format.DurationSeconds != 3600 {
			t.Fatalf("WASSCE default format: %s", r.body)
		}
	})

	t.Run("catalogue errors use the envelope", func(t *testing.T) {
		tests := []struct {
			path   string
			status int
			code   string
		}{
			{"/v1/exams/neco/subjects", 404, "not_found"},
			{"/v1/exams/utme/subjects/astrology", 404, "not_found"},
			// UTME does not offer Further Mathematics, even though the subject exists.
			{"/v1/exams/utme/subjects/further-mathematics", 404, "not_found"},
			{"/v1/exams/utme/subjects/Bad_Slug", 422, "validation_failed"},
			{"/v1/nothing-here", 404, "not_found"},
		}
		for _, tt := range tests {
			r := e.call("GET", tt.path, nil, nil)
			if r.status != tt.status || r.errorCode(t) != tt.code {
				t.Errorf("%s: %d %s, want %d %s", tt.path, r.status, r.body, tt.status, tt.code)
			}
		}
	})

	t.Run("profile requires a valid token", func(t *testing.T) {
		user := uuid.New()
		tests := []struct {
			name    string
			headers map[string]string
		}{
			{"no header", nil},
			{"not bearer", map[string]string{"Authorization": "Basic abc"}},
			{"garbage", bearer("abc.def.ghi")},
			{"expired", bearer(token(t, user, func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Minute * 5).Unix() }))},
			{"wrong audience", bearer(token(t, user, func(c jwt.MapClaims) { c["aud"] = "anon" }))},
			{"wrong issuer", bearer(token(t, user, func(c jwt.MapClaims) { c["iss"] = "http://elsewhere" }))},
		}
		for _, tt := range tests {
			for _, method := range []string{"GET", "PATCH"} {
				var body any
				if method == "PATCH" {
					body = map[string]any{"firstName": "X"}
				}
				r := e.call(method, "/v1/me", body, tt.headers)
				if r.status != 401 || r.errorCode(t) != "unauthenticated" {
					t.Errorf("%s %s: %d %s", method, tt.name, r.status, r.body)
				}
			}
		}
		var n int
		if err := e.st.Pool().QueryRow(context.Background(), `SELECT count(*) FROM profiles WHERE id = $1`, user).Scan(&n); err != nil || n != 0 {
			t.Fatalf("a refused request created a profile (n=%d, err=%v)", n, err)
		}
	})

	t.Run("profile lifecycle", func(t *testing.T) {
		user := uuid.New()
		auth := bearer(token(t, user, nil))

		r := e.call("GET", "/v1/me", nil, auth)
		var p api.Profile
		r.decode(t, &p)
		if r.status != 200 || p.Id != user || p.FirstName != "Chidi" || p.Onboarded || p.Plan.Code != "free" {
			t.Fatalf("new profile: %d %s", r.status, r.body)
		}
		if len(p.Roles) != 1 || p.Roles[0] != api.RoleStudent {
			t.Fatalf("a new account must be a student and nothing else: %v", p.Roles)
		}

		var utme api.ExamSubjectList
		e.call("GET", "/v1/exams/utme/subjects", nil, nil).decode(t, &utme)
		combo := []uuid.UUID{utme.Data[0].Id, utme.Data[1].Id, utme.Data[2].Id, utme.Data[3].Id}

		invalid := []struct {
			name  string
			body  any
			field string
		}{
			{"under 18 without consent", map[string]any{"isUnder18": true}, "guardianConsent"},
			{"unknown exam", map[string]any{"targetExam": "neco"}, "targetExam"},
			{"unknown subject", map[string]any{"subjectIds": []uuid.UUID{uuid.New()}}, "subjectIds"},
			{"blank name", map[string]any{"firstName": "   "}, "firstName"},
		}
		for _, tt := range invalid {
			r := e.call("PATCH", "/v1/me", tt.body, auth)
			var er api.ErrorResponse
			r.decode(t, &er)
			if r.status != 422 || er.Error.Fields == nil || (*er.Error.Fields)[0].Field != tt.field {
				t.Errorf("%s: %d %s", tt.name, r.status, r.body)
			}
		}
		// Rejected at the boundary by the spec, before any code of ours runs.
		for name, body := range map[string]any{
			"unknown property":  map[string]any{"role": "admin"},
			"wrong type":        map[string]any{"examYear": "soon"},
			"empty object":      map[string]any{},
			"year out of range": map[string]any{"examYear": 1999},
			"not json":          "{",
		} {
			r := e.call("PATCH", "/v1/me", body, auth)
			if r.status != 422 && r.status != 400 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}

		r = e.call("PATCH", "/v1/me", map[string]any{
			"firstName": "  Chidinma  ", "targetExam": "utme", "examYear": 2027, "isUnder18": true,
			"guardianConsent": true, "termsAccepted": true, "subjectIds": combo,
			"settings": map[string]any{"fontScale": 1.2, "dataSaver": true},
		}, auth)
		r.decode(t, &p)
		if r.status != 200 || !p.Onboarded || p.FirstName != "Chidinma" || p.TargetExam == nil || *p.TargetExam != "utme" ||
			!p.GuardianConsent || !p.TermsAccepted || len(p.SubjectIds) != 4 || !p.Settings.DataSaver {
			t.Fatalf("completed profile: %d %s", r.status, r.body)
		}

		// A partial update leaves everything else alone.
		r = e.call("PATCH", "/v1/me", map[string]any{"examYear": 2028}, auth)
		r.decode(t, &p)
		if p.ExamYear == nil || *p.ExamYear != 2028 || p.FirstName != "Chidinma" || len(p.SubjectIds) != 4 || !p.Onboarded {
			t.Fatalf("partial update changed other fields: %s", r.body)
		}
		// Consent cannot be withdrawn while still under 18.
		if r = e.call("PATCH", "/v1/me", map[string]any{"guardianConsent": false}, auth); r.status != 422 {
			t.Fatalf("consent withdrawn while under 18: %d %s", r.status, r.body)
		}

		// Another student sees only their own record.
		other := uuid.New()
		var q api.Profile
		e.call("GET", "/v1/me", nil, bearer(token(t, other, nil))).decode(t, &q)
		if q.Id != other || q.Onboarded || len(q.SubjectIds) != 0 || q.ExamYear != nil {
			t.Fatalf("second student's profile carries someone else's data: %+v", q)
		}

		// Staff roles come from the database, never from the token.
		if _, err := e.st.Pool().Exec(context.Background(), `INSERT INTO roles (profile_id, role) VALUES ($1, 'editor')`, user); err != nil {
			t.Fatal(err)
		}
		e.call("GET", "/v1/me", nil, auth).decode(t, &p)
		if len(p.Roles) != 2 || p.Roles[1] != api.RoleEditor {
			t.Fatalf("roles: %v", p.Roles)
		}
		claimsAdmin := bearer(token(t, other, func(c jwt.MapClaims) {
			c["role"] = "admin"
			c["app_metadata"] = map[string]any{"role": "admin", "roles": []string{"admin"}}
		}))
		e.call("GET", "/v1/me", nil, claimsAdmin).decode(t, &q)
		if len(q.Roles) != 1 {
			t.Fatalf("a role claimed in the token was honoured: %v", q.Roles)
		}

		if _, err := e.st.Pool().Exec(context.Background(), `UPDATE profiles SET status = 'suspended' WHERE id = $1`, user); err != nil {
			t.Fatal(err)
		}
		if r = e.call("GET", "/v1/me", nil, auth); r.status != 403 || r.errorCode(t) != "account_suspended" {
			t.Fatalf("suspended account: %d %s", r.status, r.body)
		}
		if r = e.call("PATCH", "/v1/me", map[string]any{"examYear": 2029}, auth); r.status != 403 {
			t.Fatalf("suspended account could still write: %d %s", r.status, r.body)
		}
	})

	t.Run("an oversized body is refused", func(t *testing.T) {
		big := `{"firstName":"` + strings.Repeat("a", 2<<20) + `"}`
		r := e.call("PATCH", "/v1/me", big, bearer(token(t, uuid.New(), nil)))
		if r.status < 400 || r.status >= 500 {
			t.Fatalf("2 MB body: %d", r.status)
		}
	})

	t.Run("internal errors do not leak detail", func(t *testing.T) {
		// A second server over a closed pool: every query fails.
		ctx := context.Background()
		broken, err := store.Open(ctx, testutil.Postgres(t), 1)
		if err != nil {
			t.Fatal(err)
		}
		broken.Close()
		h, err := edhttp.NewRouter(edhttp.Deps{
			Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Version: "test",
			Catalogue: service.NewCatalogue(broken), Profiles: service.NewProfiles(broken),
			Verifier: nil, Limiter: edhttp.NewRedisLimiter(e.rdb), RateLimitPerMin: 1000,
			Readiness: []edhttp.ReadinessCheck{{Name: "database", Check: broken.Ping}},
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/exams", nil))
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "pool") || !strings.Contains(rec.Body.String(), `"internal"`) {
			t.Fatalf("broken database: %d %s", rec.Code, rec.Body)
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/readyz", nil))
		if rec.Code != 503 || !strings.Contains(rec.Body.String(), `"unavailable"`) {
			t.Fatalf("readyz with a broken database: %d %s", rec.Code, rec.Body)
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
		if rec.Code != 200 {
			t.Fatalf("liveness must not depend on the database: %d", rec.Code)
		}
	})
}

func TestRateLimit(t *testing.T) {
	e := newEnv(t, 3)
	for i := 1; i <= 3; i++ {
		if r := e.call("GET", "/v1/exams", nil, nil); r.status != 200 {
			t.Fatalf("request %d: %d", i, r.status)
		}
	}
	r := e.call("GET", "/v1/exams", nil, nil)
	if r.status != 429 || r.errorCode(t) != "rate_limited" || r.header.Get("Retry-After") == "" {
		t.Fatalf("fourth request: %d %s (Retry-After %q)", r.status, r.body, r.header.Get("Retry-After"))
	}
	// A spoofed forwarding header does not buy a fresh budget when no proxy is trusted.
	if r = e.call("GET", "/v1/exams", nil, map[string]string{"X-Forwarded-For": "203.0.113.9"}); r.status != 429 {
		t.Fatalf("spoofed X-Forwarded-For escaped the limit: %d", r.status)
	}
	for i := 0; i < 20; i++ {
		if r := e.call("GET", "/healthz", nil, nil); r.status != 200 {
			t.Fatalf("probe was rate limited: %d", r.status)
		}
	}
}

// Students who share one network address (a school, a mobile carrier) must not use up each
// other's allowance.
func TestRateLimitIsPerStudent(t *testing.T) {
	e := newEnv(t, 3)
	first, second := bearer(token(t, uuid.New(), nil)), bearer(token(t, uuid.New(), nil))
	for i := 1; i <= 3; i++ {
		if r := e.call("GET", "/v1/me", nil, first); r.status != 200 {
			t.Fatalf("first student, request %d: %d %s", i, r.status, r.body)
		}
	}
	if r := e.call("GET", "/v1/me", nil, first); r.status != 429 || r.header.Get("Retry-After") == "" {
		t.Fatalf("first student's fourth request: %d", r.status)
	}
	// Same address, different student: unaffected.
	if r := e.call("GET", "/v1/me", nil, second); r.status != 200 {
		t.Fatalf("second student was limited by the first: %d %s", r.status, r.body)
	}
	// Public pages from that address still have their own allowance.
	if r := e.call("GET", "/v1/exams", nil, nil); r.status != 200 {
		t.Fatalf("anonymous request was limited by signed-in traffic: %d", r.status)
	}
	// Made-up tokens are refused as unauthenticated until the address ceiling, then limited.
	bad := bearer("not-a-token")
	limited := false
	for i := 0; i < 3*20+2; i++ {
		switch r := e.call("GET", "/v1/me", nil, bad); r.status {
		case 401:
		case 429:
			limited = true
		default:
			t.Fatalf("bad token: %d", r.status)
		}
	}
	if !limited {
		t.Fatal("a flood of bad tokens from one address was never limited")
	}
}

// Redis only counts requests, so losing it is reported without taking the API out of service.
func TestReadyWithoutAnOptionalDependency(t *testing.T) {
	down := func(context.Context) error { return errors.New("refused") }
	for _, tc := range []struct {
		optional bool
		status   int
		word     string
	}{{true, http.StatusOK, `"status":"ok"`}, {false, http.StatusServiceUnavailable, `"status":"unavailable"`}} {
		h, err := edhttp.NewRouter(edhttp.Deps{
			Log: slog.New(slog.DiscardHandler), Version: "test", Limiter: edhttp.NewMemoryLimiter(), RateLimitPerMin: 100,
			Readiness: []edhttp.ReadinessCheck{{Name: "redis", Optional: tc.optional, Check: down}},
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.word) || !strings.Contains(rec.Body.String(), `"failed"`) {
			t.Errorf("optional %v: %d %s", tc.optional, rec.Code, rec.Body)
		}
	}
}
