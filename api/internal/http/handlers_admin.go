package http

import (
	"context"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// AdminService is what the staff handlers call. It decides who may do what; the handlers only
// pass on who is asking.
type AdminService interface {
	Overview(ctx context.Context, who auth.Identity) (service.AdminOverview, error)
	ListPayments(ctx context.Context, who auth.Identity, f service.PaymentFilter) ([]service.Payment, string, error)
	GetPayment(ctx context.Context, who auth.Identity, id uuid.UUID) (service.AdminPayment, error)
	ReconcilePayment(ctx context.Context, who auth.Identity, id uuid.UUID) (service.AdminPayment, error)
	GetWallet(ctx context.Context, who auth.Identity, profileID uuid.UUID, limit int, cursor string) (service.AdminWallet, error)
	AdjustWallet(ctx context.Context, who auth.Identity, profileID uuid.UUID, delta int64, note string, requestID *uuid.UUID) (service.AdminWallet, error)
	ResolveReview(ctx context.Context, who auth.Identity, id uuid.UUID, reason, note string) (service.AdminPayment, error)
	Questions(ctx context.Context, who auth.Identity, f service.QuestionFilter) ([]service.AdminQuestionSummary, string, error)
	Question(ctx context.Context, who auth.Identity, id uuid.UUID) (service.AdminQuestion, error)
	CreateQuestion(ctx context.Context, who auth.Identity, in service.QuestionInput) (service.AdminQuestion, error)
	UpdateQuestion(ctx context.Context, who auth.Identity, id uuid.UUID, in service.QuestionInput) (service.AdminQuestion, error)
	TransitionQuestion(ctx context.Context, who auth.Identity, id uuid.UUID, to, note string) (service.AdminQuestion, error)
	BulkTransition(ctx context.Context, who auth.Identity, ids []uuid.UUID, to, note string) ([]service.TransitionResult, error)
	Duplicates(ctx context.Context, who auth.Identity, id uuid.UUID) ([]service.QuestionDuplicate, error)
	CreateImport(ctx context.Context, who auth.Identity, filename, format, text string) (service.ImportBatch, error)
	Imports(ctx context.Context, who auth.Identity, limit int, cursor string) ([]service.ImportBatch, string, error)
	Import(ctx context.Context, who auth.Identity, id uuid.UUID, kind string, limit int, cursor string) (service.ImportBatch, []service.ImportRowView, string, error)
	CommitImport(ctx context.Context, who auth.Identity, id uuid.UUID, includeDuplicates bool) (service.ImportBatch, error)
	DiscardImport(ctx context.Context, who auth.Identity, id uuid.UUID) (service.ImportBatch, error)
	ListStaff(ctx context.Context, who auth.Identity) ([]service.StaffMember, error)
	SetRoles(ctx context.Context, who auth.Identity, profileID uuid.UUID, roles []string) (service.StaffMember, error)
	AuditLog(ctx context.Context, who auth.Identity, f service.AuditFilter) ([]service.AuditEntry, string, error)
	Reports(ctx context.Context, who auth.Identity, f service.ReportFilter) ([]service.QuestionReport, string, error)
	ResolveReport(ctx context.Context, who auth.Identity, id uuid.UUID, outcome, resolution string) (service.QuestionReport, error)
}

// signedIn reads the verified identity. Admin routes accept a bearer token only, so the
// middleware has always set one; the error is for a route wired wrongly.
func signedIn(ctx context.Context) (auth.Identity, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return auth.Identity{}, errUnauthenticated
	}
	return who, nil
}

func intOr(v *int, fallback int) int {
	if v == nil {
		return fallback
	}
	return *v
}

func strOr(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// optional turns an empty string into an absent field.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func cursorOut(next string) *string { return optional(next) }

func (h *handlers) GetAdminOverview(ctx context.Context, _ api.GetAdminOverviewRequestObject) (api.GetAdminOverviewResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	o, err := h.admin.Overview(ctx, who)
	if err != nil {
		return nil, err
	}
	out := api.GetAdminOverview200JSONResponse{
		Questions:      api.QuestionCounts{Draft: o.Questions.Draft, InReview: o.Questions.InReview, Published: o.Questions.Published, Retired: o.Questions.Retired},
		ReviewableByMe: o.ReviewableByMe, OpenReports: o.OpenReports, Coverage: make([]api.SubjectCoverage, 0, len(o.Coverage)),
	}
	if o.Payments != nil {
		out.Payments = &api.PaymentCounts{Pending: o.Payments.Pending, NeedsReview: o.Payments.NeedsReview}
	}
	for _, c := range o.Coverage {
		out.Coverage = append(out.Coverage, api.SubjectCoverage{
			ExamCode: c.ExamCode, SubjectSlug: c.SubjectSlug, SubjectName: c.SubjectName,
			PublishedQuestions: c.PublishedQuestions, FormatQuestionCount: c.FormatQuestionCount, Shortened: c.Shortened,
		})
	}
	return out, nil
}

func (h *handlers) ListAdminQuestions(ctx context.Context, req api.ListAdminQuestionsRequestObject) (api.ListAdminQuestionsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	f := service.QuestionFilter{
		SubjectSlug: strOr(p.SubjectSlug), ExamCode: strOr(p.ExamCode), Search: strOr(p.Q), TopicID: p.TopicId, Year: p.Year,
		Mine: p.Mine != nil && *p.Mine, Limit: intOr(p.Limit, 0), Cursor: strOr(p.Cursor),
	}
	if p.Status != nil {
		f.Status = string(*p.Status)
	}
	rows, next, err := h.admin.Questions(ctx, who, f)
	if err != nil {
		return nil, err
	}
	body := api.AdminQuestionList{Data: make([]api.AdminQuestionSummary, 0, len(rows)), NextCursor: cursorOut(next)}
	for _, r := range rows {
		body.Data = append(body.Data, api.AdminQuestionSummary{
			Id: r.ID, Status: api.QuestionStatus(r.Status), Type: api.QuestionType(r.Type), SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
			TopicId: r.TopicID, TopicName: optional(r.TopicName), ExamCode: r.ExamCode, Year: r.Year, StemExcerpt: r.StemExcerpt,
			IsSample: r.IsSample, CreatedByName: optional(r.CreatedByName), UpdatedAt: r.UpdatedAt,
		})
	}
	return api.ListAdminQuestions200JSONResponse(body), nil
}

func toQuestionInput(b *api.AdminQuestionInput) service.QuestionInput {
	in := service.QuestionInput{
		SubjectSlug: b.SubjectSlug, TopicID: b.TopicId, ExamCode: b.ExamCode, Year: b.Year, Type: string(b.Type),
		Stem: b.Stem, Lang: b.Lang, Dir: string(b.Dir), PassageID: b.PassageId, Difficulty: b.Difficulty,
		Explanation: b.Explanation, Source: b.Source, Licence: b.Licence, Options: make([]service.OptionInput, 0, len(b.Options)),
	}
	for _, o := range b.Options {
		opt := service.OptionInput{Label: string(o.Label), Body: o.Body, Lang: o.Lang, IsCorrect: o.IsCorrect}
		if o.Dir != nil {
			d := string(*o.Dir)
			opt.Dir = &d
		}
		in.Options = append(in.Options, opt)
	}
	return in
}

func toPersonRef(p *service.PersonRef) *api.PersonRef {
	if p == nil {
		return nil
	}
	return &api.PersonRef{Id: p.ID, FirstName: p.FirstName}
}

func toAdminQuestion(q service.AdminQuestion) api.AdminQuestion {
	out := api.AdminQuestion{
		Id: q.ID, Status: api.QuestionStatus(q.Status), Type: api.QuestionType(q.Type), SubjectSlug: q.SubjectSlug, SubjectName: q.SubjectName,
		TopicId: q.TopicID, TopicName: optional(q.TopicName), ExamCode: q.ExamCode, Year: q.Year,
		Stem: q.Stem, Lang: q.Lang, Dir: api.Direction(q.Dir), Difficulty: q.Difficulty, Explanation: q.Explanation,
		Source: q.Source, Licence: q.Licence, IsSample: q.IsSample,
		CreatedBy: toPersonRef(q.CreatedBy), ReviewedBy: toPersonRef(q.ReviewedBy),
		CreatedAt: q.CreatedAt, UpdatedAt: q.UpdatedAt, PublishedAt: q.PublishedAt,
		Options:   make([]api.AdminOption, 0, len(q.Options)),
		Revisions: make([]api.QuestionRevision, 0, len(q.Revisions)),
	}
	if q.Passage != nil {
		out.Passage = &api.Passage{Id: q.Passage.ID, Title: q.Passage.Title, Body: q.Passage.Body, Lang: q.Passage.Lang, Dir: api.Direction(q.Passage.Dir)}
	}
	for _, o := range q.Options {
		ao := api.AdminOption{Id: o.ID, Label: api.OptionLabel(o.Label), Body: o.Body, Lang: o.Lang, IsCorrect: o.IsCorrect}
		if o.Dir != nil {
			d := api.Direction(*o.Dir)
			ao.Dir = &d
		}
		out.Options = append(out.Options, ao)
	}
	for _, r := range q.Revisions {
		out.Revisions = append(out.Revisions, api.QuestionRevision{Id: r.ID, ChangedByName: optional(r.ChangedByName), CreatedAt: r.CreatedAt})
	}
	if q.ReviewNote != nil {
		out.ReviewNote = &api.ReviewNote{Note: q.ReviewNote.Note, ByName: optional(q.ReviewNote.ByName), At: q.ReviewNote.At}
	}
	return out
}

func (h *handlers) CreateAdminQuestion(ctx context.Context, req api.CreateAdminQuestionRequestObject) (api.CreateAdminQuestionResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	q, err := h.admin.CreateQuestion(ctx, who, toQuestionInput(req.Body))
	if err != nil {
		return nil, err
	}
	return api.CreateAdminQuestion201JSONResponse(toAdminQuestion(q)), nil
}

func (h *handlers) GetAdminQuestion(ctx context.Context, req api.GetAdminQuestionRequestObject) (api.GetAdminQuestionResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	q, err := h.admin.Question(ctx, who, req.QuestionId)
	if err != nil {
		return nil, err
	}
	return api.GetAdminQuestion200JSONResponse(toAdminQuestion(q)), nil
}

func (h *handlers) UpdateAdminQuestion(ctx context.Context, req api.UpdateAdminQuestionRequestObject) (api.UpdateAdminQuestionResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	q, err := h.admin.UpdateQuestion(ctx, who, req.QuestionId, toQuestionInput(req.Body))
	if err != nil {
		return nil, err
	}
	return api.UpdateAdminQuestion200JSONResponse(toAdminQuestion(q)), nil
}

func (h *handlers) TransitionAdminQuestion(ctx context.Context, req api.TransitionAdminQuestionRequestObject) (api.TransitionAdminQuestionResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	q, err := h.admin.TransitionQuestion(ctx, who, req.QuestionId, string(req.Body.To), strOr(req.Body.Note))
	if err != nil {
		return nil, err
	}
	return api.TransitionAdminQuestion200JSONResponse(toAdminQuestion(q)), nil
}

func (h *handlers) BulkTransitionAdminQuestions(ctx context.Context, req api.BulkTransitionAdminQuestionsRequestObject) (api.BulkTransitionAdminQuestionsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	results, err := h.admin.BulkTransition(ctx, who, req.Body.Ids, string(req.Body.To), strOr(req.Body.Note))
	if err != nil {
		return nil, err
	}
	out := api.BulkTransitionAdminQuestions200JSONResponse{Results: make([]api.QuestionTransitionOutcome, 0, len(results))}
	for _, r := range results {
		item := api.QuestionTransitionOutcome{Id: r.ID, Ok: r.Err == nil}
		if r.Err != nil {
			item.Error = &api.Problem{Code: string(r.Err.Code), Message: r.Err.Message}
		} else {
			status := api.QuestionStatus(r.Status)
			item.Status = &status
		}
		out.Results = append(out.Results, item)
	}
	return out, nil
}

func (h *handlers) ListAdminQuestionDuplicates(ctx context.Context, req api.ListAdminQuestionDuplicatesRequestObject) (api.ListAdminQuestionDuplicatesResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := h.admin.Duplicates(ctx, who, req.QuestionId)
	if err != nil {
		return nil, err
	}
	out := api.ListAdminQuestionDuplicates200JSONResponse{Data: make([]api.QuestionDuplicate, 0, len(rows))}
	for _, d := range rows {
		out.Data = append(out.Data, api.QuestionDuplicate{Id: d.ID, Status: api.QuestionStatus(d.Status), StemExcerpt: d.StemExcerpt, Similarity: f32(d.Similarity)})
	}
	return out, nil
}

func toImportBatch(b service.ImportBatch) api.ImportBatch {
	return api.ImportBatch{
		Id: b.ID, Filename: b.Filename, Format: api.ImportBatchFormat(b.Format), Status: api.ImportBatchStatus(b.Status),
		Counts:       api.ImportCounts{Total: b.Counts.Total, Valid: b.Counts.Valid, Error: b.Counts.Error, Duplicate: b.Counts.Duplicate},
		ImportedRows: b.ImportedRows, CreatedBy: toPersonRef(b.CreatedBy), CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
	}
}

func (h *handlers) CreateAdminImport(ctx context.Context, req api.CreateAdminImportRequestObject) (api.CreateAdminImportResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	b, err := h.admin.CreateImport(ctx, who, req.Body.Filename, string(req.Body.Format), req.Body.Content)
	if err != nil {
		return nil, err
	}
	return api.CreateAdminImport201JSONResponse(toImportBatch(b)), nil
}

func (h *handlers) ListAdminImports(ctx context.Context, req api.ListAdminImportsRequestObject) (api.ListAdminImportsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	rows, next, err := h.admin.Imports(ctx, who, intOr(req.Params.Limit, 0), strOr(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	body := api.ImportBatchList{Data: make([]api.ImportBatch, 0, len(rows)), NextCursor: cursorOut(next)}
	for _, b := range rows {
		body.Data = append(body.Data, toImportBatch(b))
	}
	return api.ListAdminImports200JSONResponse(body), nil
}

func toImportRow(r service.ImportRowView) api.ImportRow {
	q := r.Question
	out := api.ImportRow{
		RowNumber: r.Number, Status: api.ImportRowStatus(r.Status), DuplicateOfRow: r.DuplicateOfRow, QuestionId: r.QuestionID,
		Errors: make([]api.FieldProblem, 0, len(r.Errors)),
		Question: api.ImportRowQuestion{
			Subject: optional(q.Subject), Topic: optional(q.Topic), Exam: optional(q.Exam), Year: q.Year, Stem: optional(q.Stem),
			Answer: optional(q.Answer), Explanation: optional(q.Explanation), Difficulty: &q.Difficulty,
			Source: optional(q.Source), Licence: optional(q.Licence), Lang: optional(q.Lang), Dir: optional(q.Dir),
			PassageTitle: optional(q.PassageTitle), Passage: optional(q.Passage),
			Options: make([]api.ImportRowOption, 0, len(q.Options)),
		},
	}
	for _, o := range q.Options {
		out.Question.Options = append(out.Question.Options, api.ImportRowOption{Label: o.Label, Body: o.Body})
	}
	for _, e := range r.Errors {
		out.Errors = append(out.Errors, api.FieldProblem{Field: e.Field, Message: e.Message})
	}
	if d := r.DuplicateOf; d != nil {
		out.DuplicateOf = &api.ImportRowDuplicate{Id: d.ID, Similarity: f32(d.Similarity), StemExcerpt: optional(d.StemExcerpt)}
		if d.Status != "" {
			status := api.QuestionStatus(d.Status)
			out.DuplicateOf.Status = &status
		}
	}
	return out
}

func (h *handlers) GetAdminImport(ctx context.Context, req api.GetAdminImportRequestObject) (api.GetAdminImportResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	kind := ""
	if req.Params.Rows != nil {
		kind = string(*req.Params.Rows)
	}
	batch, rows, next, err := h.admin.Import(ctx, who, req.ImportId, kind, intOr(req.Params.Limit, 0), strOr(req.Params.Cursor))
	if err != nil {
		return nil, err
	}
	body := api.ImportBatchDetail{Batch: toImportBatch(batch), Rows: make([]api.ImportRow, 0, len(rows)), NextCursor: cursorOut(next)}
	for _, r := range rows {
		body.Rows = append(body.Rows, toImportRow(r))
	}
	return api.GetAdminImport200JSONResponse(body), nil
}

func (h *handlers) CommitAdminImport(ctx context.Context, req api.CommitAdminImportRequestObject) (api.CommitAdminImportResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	include := req.Body != nil && req.Body.IncludeDuplicates != nil && *req.Body.IncludeDuplicates
	b, err := h.admin.CommitImport(ctx, who, req.ImportId, include)
	if err != nil {
		return nil, err
	}
	return api.CommitAdminImport200JSONResponse(toImportBatch(b)), nil
}

func (h *handlers) DiscardAdminImport(ctx context.Context, req api.DiscardAdminImportRequestObject) (api.DiscardAdminImportResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	b, err := h.admin.DiscardImport(ctx, who, req.ImportId)
	if err != nil {
		return nil, err
	}
	return api.DiscardAdminImport200JSONResponse(toImportBatch(b)), nil
}

func toStaffMember(m service.StaffMember) api.StaffMember {
	out := api.StaffMember{ProfileId: m.ProfileID, FirstName: m.FirstName, GrantedAt: m.GrantedAt, Roles: make([]api.StaffRole, 0, len(m.Roles))}
	for _, r := range m.Roles {
		out.Roles = append(out.Roles, api.StaffRole(r))
	}
	return out
}

func (h *handlers) ListAdminStaff(ctx context.Context, _ api.ListAdminStaffRequestObject) (api.ListAdminStaffResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	staff, err := h.admin.ListStaff(ctx, who)
	if err != nil {
		return nil, err
	}
	out := api.ListAdminStaff200JSONResponse{Data: make([]api.StaffMember, 0, len(staff))}
	for _, m := range staff {
		out.Data = append(out.Data, toStaffMember(m))
	}
	return out, nil
}

func (h *handlers) SetAdminStaffRoles(ctx context.Context, req api.SetAdminStaffRolesRequestObject) (api.SetAdminStaffRolesResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	roles := make([]string, 0, len(req.Body.Roles))
	for _, r := range req.Body.Roles {
		roles = append(roles, string(r))
	}
	m, err := h.admin.SetRoles(ctx, who, req.ProfileId, roles)
	if err != nil {
		return nil, err
	}
	return api.SetAdminStaffRoles200JSONResponse(toStaffMember(m)), nil
}

func (h *handlers) ListAdminAuditLog(ctx context.Context, req api.ListAdminAuditLogRequestObject) (api.ListAdminAuditLogResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	rows, next, err := h.admin.AuditLog(ctx, who, service.AuditFilter{
		EntityType: strOr(p.EntityType), EntityID: strOr(p.EntityId), ActorID: p.ActorId, Limit: intOr(p.Limit, 0), Cursor: strOr(p.Cursor),
	})
	if err != nil {
		return nil, err
	}
	body := api.AuditEntryList{Data: make([]api.AuditEntry, 0, len(rows)), NextCursor: cursorOut(next)}
	for _, e := range rows {
		entry := api.AuditEntry{
			Id: e.ID, ActorId: e.ActorID, ActorName: optional(e.ActorName), ActorRole: e.ActorRole, Action: e.Action,
			EntityType: e.EntityType, EntityId: e.EntityID, RequestId: e.RequestID, CreatedAt: e.CreatedAt,
		}
		if e.Before != nil {
			entry.Before = &e.Before
		}
		if e.After != nil {
			entry.After = &e.After
		}
		body.Data = append(body.Data, entry)
	}
	return api.ListAdminAuditLog200JSONResponse(body), nil
}
