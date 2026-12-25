package http

import (
	"context"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

func (h *handlers) ListDownloads(ctx context.Context, _ api.ListDownloadsRequestObject) (api.ListDownloadsResponseObject, error) {
	allowed, options, err := h.practice.DownloadOptions(ctx, caller(ctx))
	if err != nil {
		return nil, err
	}
	downloads, err := h.practice.Downloads(ctx, caller(ctx))
	if err != nil {
		return nil, err
	}
	body := api.DownloadList{Allowed: allowed, LifetimeDays: service.DownloadLifetimeDays, MaxQuestions: service.MaxDownloadQuestions,
		Data: make([]api.Download, 0, len(downloads)), Options: make([]api.DownloadOption, 0, len(options))}
	for _, d := range downloads {
		body.Data = append(body.Data, toDownload(d))
	}
	for _, o := range options {
		body.Options = append(body.Options, api.DownloadOption{ExamCode: o.ExamCode, SubjectSlug: o.SubjectSlug, SubjectName: o.SubjectName,
			Year: o.Year, QuestionCount: o.QuestionCount, EstimatedBytes: o.EstimatedBytes})
	}
	return api.ListDownloads200JSONResponse(body), nil
}

func (h *handlers) CreateDownload(ctx context.Context, req api.CreateDownloadRequestObject) (api.CreateDownloadResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	c, err := h.practice.CreateDownload(ctx, caller(ctx), service.NewPracticeSet{
		ExamCode: req.Body.ExamCode, SubjectSlug: req.Body.SubjectSlug, Year: req.Body.Year, Count: req.Body.Count,
		ClientRequestID: &req.Body.ClientRequestId, UsePoints: req.Body.UsePoints != nil && *req.Body.UsePoints, MaxPoints: req.Body.MaxPoints,
	})
	if err != nil {
		return nil, err
	}
	return api.CreateDownload201JSONResponse(toDownloadContent(c)), nil
}

func (h *handlers) GetDownloadContent(ctx context.Context, req api.GetDownloadContentRequestObject) (api.GetDownloadContentResponseObject, error) {
	c, err := h.practice.DownloadContent(ctx, caller(ctx), req.DownloadId)
	if err != nil {
		return nil, err
	}
	return api.GetDownloadContent200JSONResponse(toDownloadContent(c)), nil
}

func (h *handlers) SyncOfflineAttempts(ctx context.Context, req api.SyncOfflineAttemptsRequestObject) (api.SyncOfflineAttemptsResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	results := make([]service.OfflineResult, 0, len(req.Body.Attempts))
	for _, a := range req.Body.Attempts {
		r := service.OfflineResult{DownloadID: a.DownloadId, Finished: a.Finished, Answers: make([]service.OfflineAnswer, 0, len(a.Answers))}
		for _, ans := range a.Answers {
			o := service.OfflineAnswer{QuestionID: ans.QuestionId, OptionID: ans.OptionId, AnsweredAt: ans.AnsweredAt}
			if ans.TimeSpentMs != nil {
				o.TimeSpentMs = *ans.TimeSpentMs
			}
			r.Answers = append(r.Answers, o)
		}
		results = append(results, r)
	}
	outcomes, err := h.practice.SyncOffline(ctx, caller(ctx), results)
	if err != nil {
		return nil, err
	}
	var body api.SyncOfflineAttempts200JSONResponse
	body.Data = make([]api.SyncOutcome, 0, len(outcomes))
	for _, o := range outcomes {
		if !o.Found {
			body.Data = append(body.Data, api.SyncOutcome{DownloadId: o.DownloadID, Outcome: api.SyncOutcomeOutcome("not_found")})
			continue
		}
		status := api.PracticeSetStatus(o.Status)
		body.Data = append(body.Data, api.SyncOutcome{DownloadId: o.DownloadID, Outcome: api.SyncOutcomeOutcome("saved"), Status: &status,
			QuestionCount: &o.QuestionCount, AnsweredCount: &o.AnsweredCount, CorrectCount: &o.CorrectCount})
	}
	return body, nil
}

func toDownload(d service.Download) api.Download {
	return api.Download{Id: d.ID, ExamCode: d.ExamCode, SubjectSlug: d.SubjectSlug, SubjectName: d.SubjectName, Year: d.Year,
		QuestionCount: d.QuestionCount, ByteSize: d.ByteSize, Status: api.PracticeSetStatus(d.Status), CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt}
}

func toDownloadContent(c service.DownloadContent) api.DownloadContent {
	out := api.DownloadContent{Download: toDownload(c.Download), Set: toPracticeSet(c.Set), Keys: make([]api.DownloadKey, 0, len(c.Keys))}
	for _, k := range c.Keys {
		out.Keys = append(out.Keys, api.DownloadKey{QuestionId: k.QuestionID, CorrectOptionId: k.CorrectOptionID, Explanation: k.Explanation})
	}
	return out
}
