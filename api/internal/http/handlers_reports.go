package http

import (
	"context"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// ReportService is what the students' report handlers call. The staff side is on AdminService.
type ReportService interface {
	Create(ctx context.Context, who auth.Identity, questionID uuid.UUID, reason, note string) (service.QuestionReport, error)
	Mine(ctx context.Context, who auth.Identity) ([]service.QuestionReport, error)
}

func (h *handlers) ReportQuestion(ctx context.Context, req api.ReportQuestionRequestObject) (api.ReportQuestionResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	r, err := h.reports.Create(ctx, who, req.QuestionId, string(req.Body.Reason), strOr(req.Body.Note))
	if err != nil {
		return nil, err
	}
	return api.ReportQuestion201JSONResponse(toReport(r)), nil
}

func (h *handlers) ListMyReports(ctx context.Context, _ api.ListMyReportsRequestObject) (api.ListMyReportsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	reports, err := h.reports.Mine(ctx, who)
	if err != nil {
		return nil, err
	}
	body := api.ListMyReports200JSONResponse{Data: make([]api.QuestionReport, 0, len(reports))}
	for _, r := range reports {
		body.Data = append(body.Data, toReport(r))
	}
	return body, nil
}

func (h *handlers) ListAdminReports(ctx context.Context, req api.ListAdminReportsRequestObject) (api.ListAdminReportsResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	f := service.ReportFilter{QuestionID: req.Params.QuestionId, Limit: intOr(req.Params.Limit, 0), Cursor: strOr(req.Params.Cursor)}
	if req.Params.Status != nil {
		f.Status = string(*req.Params.Status)
	}
	reports, next, err := h.admin.Reports(ctx, who, f)
	if err != nil {
		return nil, err
	}
	body := api.AdminReportList{Data: make([]api.AdminQuestionReport, 0, len(reports)), NextCursor: cursorOut(next)}
	for _, r := range reports {
		body.Data = append(body.Data, toAdminReport(r))
	}
	return api.ListAdminReports200JSONResponse(body), nil
}

func (h *handlers) ResolveAdminReport(ctx context.Context, req api.ResolveAdminReportRequestObject) (api.ResolveAdminReportResponseObject, error) {
	who, err := signedIn(ctx)
	if err != nil {
		return nil, err
	}
	if req.Body == nil {
		return nil, errBodyRequired
	}
	r, err := h.admin.ResolveReport(ctx, who, req.ReportId, string(req.Body.Outcome), req.Body.Resolution)
	if err != nil {
		return nil, err
	}
	return api.ResolveAdminReport200JSONResponse(toAdminReport(r)), nil
}

func toReport(r service.QuestionReport) api.QuestionReport {
	return api.QuestionReport{
		Id: r.ID, QuestionId: r.QuestionID, Reason: api.ReportReason(r.Reason), Note: r.Note, Status: api.ReportStatus(r.Status),
		Resolution: r.Resolution, CreatedAt: r.CreatedAt, ResolvedAt: r.ResolvedAt, QuestionExcerpt: r.QuestionExcerpt,
		QuestionLang: r.QuestionLang, QuestionDir: api.Direction(r.QuestionDir), SubjectName: r.SubjectName,
	}
}

func toAdminReport(r service.QuestionReport) api.AdminQuestionReport {
	return api.AdminQuestionReport{
		Id: r.ID, QuestionId: r.QuestionID, Reason: api.ReportReason(r.Reason), Note: r.Note, Status: api.ReportStatus(r.Status),
		Resolution: r.Resolution, CreatedAt: r.CreatedAt, ResolvedAt: r.ResolvedAt, QuestionExcerpt: r.QuestionExcerpt,
		QuestionLang: r.QuestionLang, QuestionDir: api.Direction(r.QuestionDir), SubjectName: r.SubjectName,
		QuestionStatus: api.QuestionStatus(r.QuestionStatus), ReporterName: optional(r.ReporterName), ResolverName: optional(r.ResolverName),
		OpenForQuestion: r.OpenForQuestion,
	}
}
