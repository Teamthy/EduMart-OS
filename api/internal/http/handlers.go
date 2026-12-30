package http

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// CatalogueService is what the catalogue handlers call.
type CatalogueService interface {
	Exams(ctx context.Context) ([]service.Exam, error)
	Subjects(ctx context.Context, examCode string) ([]service.ExamSubject, error)
	Subject(ctx context.Context, examCode, slug string) (service.ExamSubjectDetail, error)
}

// ProfileService is what the profile handlers call.
type ProfileService interface {
	Current(ctx context.Context, who auth.Identity) (service.Profile, error)
	Update(ctx context.Context, who auth.Identity, u service.ProfileUpdate) (service.Profile, error)
	Delete(ctx context.Context, who auth.Identity, pointsLost int64) error
}

// ReadinessCheck is one dependency probe.
type ReadinessCheck struct {
	Name  string
	Check func(ctx context.Context) error
	// Optional marks a dependency the API works without. Its failure is reported, but the API
	// stays ready: a host that acts on this probe would otherwise turn a small loss into an outage.
	Optional bool
}

type handlers struct {
	version   string
	catalogue CatalogueService
	profiles  ProfileService
	practice  PracticeService
	mock      MockService
	progress  ProgressService
	reports   ReportService
	admin     AdminService
	payments  PaymentService
	media     MediaService
	checks    []ReadinessCheck

	readyMu sync.Mutex
	ready   api.Readiness
	readyAt time.Time
}

var _ api.StrictServerInterface = (*handlers)(nil)

// errUnauthenticated should be unreachable: the middleware refuses secured routes first.
var errUnauthenticated = &service.Error{Code: service.CodeUnauthenticated, Message: "Sign in to continue."}

func (h *handlers) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.HealthStatusOk, Version: h.version}, nil
}

// readyFor is how long one look at the dependencies answers for. The probe is public and not
// rate limited, so however often it is called it may not keep the database busy.
const readyFor = 2 * time.Second

func (h *handlers) GetReady(ctx context.Context, _ api.GetReadyRequestObject) (api.GetReadyResponseObject, error) {
	h.readyMu.Lock()
	defer h.readyMu.Unlock()
	if h.readyAt.IsZero() || time.Since(h.readyAt) > readyFor {
		// The answer is shared, so one caller hanging up must not make it a failure.
		h.ready, h.readyAt = h.readiness(context.WithoutCancel(ctx)), time.Now()
	}
	if h.ready.Status != api.ReadinessStatusOk {
		return api.GetReady503JSONResponse(h.ready), nil
	}
	return api.GetReady200JSONResponse(h.ready), nil
}

func (h *handlers) readiness(ctx context.Context) api.Readiness {
	out := api.Readiness{Status: api.ReadinessStatusOk}
	for _, c := range h.checks {
		entry := struct {
			Detail *string                   `json:"detail,omitempty"`
			Name   string                    `json:"name"`
			Status api.ReadinessChecksStatus `json:"status"`
		}{Name: c.Name, Status: api.ReadinessChecksStatusOk}
		if err := c.Check(ctx); err != nil {
			// The detail names the failing dependency but not its address or credentials.
			detail := "unavailable"
			var re *ReadinessError
			if errors.As(err, &re) {
				detail = re.Detail
			}
			entry.Status, entry.Detail = api.ReadinessChecksStatusFailed, &detail
			if !c.Optional {
				out.Status = api.ReadinessStatusUnavailable
			}
		}
		out.Checks = append(out.Checks, entry)
	}
	return out
}

// ReadinessError carries a detail that is safe to show in /readyz.
type ReadinessError struct{ Detail string }

func (e *ReadinessError) Error() string { return e.Detail }

// etag is a strong validator over the response body.
func etag(body any) (string, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return "", fmt.Errorf("encode response for etag: %w", err)
	}
	sum := sha256.Sum256(raw)
	return `"` + base64.RawURLEncoding.EncodeToString(sum[:12]) + `"`, nil
}

func etagMatches(header *string, tag string) bool {
	if header == nil {
		return false
	}
	for _, candidate := range strings.Split(*header, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == tag || candidate == "*" {
			return true
		}
	}
	return false
}

func (h *handlers) ListExams(ctx context.Context, req api.ListExamsRequestObject) (api.ListExamsResponseObject, error) {
	exams, err := h.catalogue.Exams(ctx)
	if err != nil {
		return nil, err
	}
	body := api.ExamList{Data: make([]api.Exam, 0, len(exams))}
	for _, e := range exams {
		body.Data = append(body.Data, toExam(e))
	}
	tag, err := etag(body)
	if err != nil {
		return nil, err
	}
	if etagMatches(req.Params.IfNoneMatch, tag) {
		return api.ListExams304Response{}, nil
	}
	return api.ListExams200JSONResponse{Body: body, Headers: api.ListExams200ResponseHeaders{ETag: &tag}}, nil
}

func (h *handlers) ListExamSubjects(ctx context.Context, req api.ListExamSubjectsRequestObject) (api.ListExamSubjectsResponseObject, error) {
	subjects, err := h.catalogue.Subjects(ctx, req.ExamCode)
	if err != nil {
		return nil, err
	}
	body := api.ExamSubjectList{Data: make([]api.ExamSubject, 0, len(subjects))}
	for _, s := range subjects {
		body.Data = append(body.Data, toExamSubject(s))
	}
	tag, err := etag(body)
	if err != nil {
		return nil, err
	}
	if etagMatches(req.Params.IfNoneMatch, tag) {
		return api.ListExamSubjects304Response{}, nil
	}
	return api.ListExamSubjects200JSONResponse{Body: body, Headers: api.ListExamSubjects200ResponseHeaders{ETag: &tag}}, nil
}

func (h *handlers) GetExamSubject(ctx context.Context, req api.GetExamSubjectRequestObject) (api.GetExamSubjectResponseObject, error) {
	d, err := h.catalogue.Subject(ctx, req.ExamCode, req.SubjectSlug)
	if err != nil {
		return nil, err
	}
	body := api.ExamSubjectDetail{Exam: toExam(d.Exam), Subject: toExamSubject(d.Subject), Topics: make([]api.Topic, 0, len(d.Topics))}
	for _, t := range d.Topics {
		body.Topics = append(body.Topics, api.Topic{Id: t.ID, Slug: t.Slug, Name: t.Name, PublishedQuestions: t.PublishedQuestions})
	}
	body.Years = make([]api.PaperYear, 0, len(d.Years))
	for _, y := range d.Years {
		body.Years = append(body.Years, api.PaperYear{Year: y.Year, PublishedQuestions: y.PublishedQuestions})
	}
	if d.Format != nil {
		body.Format = &api.ExamFormat{
			QuestionCount: d.Format.QuestionCount, DurationSeconds: d.Format.DurationSeconds,
			DurationScope: api.ExamFormatDurationScope(d.Format.DurationScope), Verified: d.Format.Verified,
		}
	}
	tag, err := etag(body)
	if err != nil {
		return nil, err
	}
	if etagMatches(req.Params.IfNoneMatch, tag) {
		return api.GetExamSubject304Response{}, nil
	}
	return api.GetExamSubject200JSONResponse{Body: body, Headers: api.GetExamSubject200ResponseHeaders{ETag: &tag}}, nil
}

func (h *handlers) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, errUnauthenticated
	}
	p, err := h.profiles.Current(ctx, who)
	if err != nil {
		return nil, err
	}
	return api.GetMe200JSONResponse(toProfile(p)), nil
}

func (h *handlers) UpdateMe(ctx context.Context, req api.UpdateMeRequestObject) (api.UpdateMeResponseObject, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, errUnauthenticated
	}
	if req.Body == nil {
		return nil, &service.Error{Code: service.CodeBadRequest, Message: "A request body is required."}
	}
	u := service.ProfileUpdate{
		FirstName: req.Body.FirstName, TargetExam: req.Body.TargetExam, ExamYear: req.Body.ExamYear,
		IsUnder18: req.Body.IsUnder18, GuardianConsent: req.Body.GuardianConsent, TermsAccepted: req.Body.TermsAccepted,
	}
	if req.Body.SubjectIds != nil {
		ids := append([]openapi_types.UUID{}, *req.Body.SubjectIds...)
		u.SubjectIDs = &ids
	}
	if req.Body.Settings != nil {
		u.Settings = &service.Settings{FontScale: float64(req.Body.Settings.FontScale), DataSaver: req.Body.Settings.DataSaver}
	}
	p, err := h.profiles.Update(ctx, who, u)
	if err != nil {
		return nil, err
	}
	return api.UpdateMe200JSONResponse(toProfile(p)), nil
}

func (h *handlers) DeleteMe(ctx context.Context, req api.DeleteMeRequestObject) (api.DeleteMeResponseObject, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, errUnauthenticated
	}
	if req.Body == nil {
		return nil, &service.Error{Code: service.CodeBadRequest, Message: "A request body is required."}
	}
	if err := h.profiles.Delete(ctx, who, req.Body.PointsLost); err != nil {
		return nil, err
	}
	return api.DeleteMe204Response{}, nil
}

func toExam(e service.Exam) api.Exam { return api.Exam{Code: e.Code, Name: e.Name, Body: e.Body} }

func toExamSubject(s service.ExamSubject) api.ExamSubject {
	return api.ExamSubject{
		Id: s.ID, Slug: s.Slug, Name: s.Name, Group: s.Group, IsCompulsory: s.IsCompulsory,
		Lang: s.Lang, Dir: api.Direction(s.Dir), PublishedQuestions: s.PublishedQuestions,
	}
}

func toProfile(p service.Profile) api.Profile {
	out := api.Profile{
		Id: p.ID, FirstName: p.FirstName, TargetExam: p.TargetExam, ExamYear: p.ExamYear, IsUnder18: p.IsUnder18,
		GuardianConsent: p.GuardianConsent, TermsAccepted: p.TermsAccepted, Onboarded: p.Onboarded,
		Plan:       api.Plan{Code: p.Plan.Code, Name: p.Plan.Name},
		Wallet:     &api.WalletSummary{Balance: p.Points},
		Settings:   api.ProfileSettings{FontScale: float32(p.Settings.FontScale), DataSaver: p.Settings.DataSaver},
		SubjectIds: append([]openapi_types.UUID{}, p.SubjectIDs...),
		Roles:      make([]api.Role, 0, len(p.Roles)),
	}
	for _, r := range p.Roles {
		out.Roles = append(out.Roles, api.Role(r))
	}
	return out
}
