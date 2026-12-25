package http

import (
	"context"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// MockService is what the mock exam handlers call.
type MockService interface {
	Plan(ctx context.Context, c service.Caller, n service.NewMockExam) (service.MockPlan, error)
	Start(ctx context.Context, c service.Caller, n service.NewMockExam) (service.MockExam, error)
	Get(ctx context.Context, c service.Caller, id uuid.UUID) (service.MockExam, error)
	Save(ctx context.Context, c service.Caller, id uuid.UUID, answers []service.MockAnswer) (service.MockSaveResult, error)
	Submit(ctx context.Context, c service.Caller, id uuid.UUID) (service.MockExam, error)
	List(ctx context.Context, c service.Caller, limit int, cursor string) ([]service.MockExamSummary, string, error)
}

func f32(v float64) float32 { return float32(v) }

func f32p(v *float64) *float32 {
	if v == nil {
		return nil
	}
	f := float32(*v)
	return &f
}

func (h *handlers) PlanMockExam(ctx context.Context, req api.PlanMockExamRequestObject) (api.PlanMockExamResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	p, err := h.mock.Plan(ctx, caller(ctx), service.NewMockExam{ExamCode: req.Body.ExamCode, SubjectSlugs: req.Body.SubjectSlugs})
	if err != nil {
		return nil, err
	}
	out := api.PlanMockExam200JSONResponse{
		Mode: api.MockMode(p.Mode), ExamCode: p.ExamCode, QuestionCount: p.QuestionCount, FullQuestionCount: p.FullQuestionCount,
		DurationSeconds: p.DurationSeconds, FullDurationSeconds: p.FullDurationSeconds, MaxScore: f32(p.MaxScore), Shortened: p.Shortened,
		Subjects: make([]api.MockPlanSubject, 0, len(p.Subjects)),
	}
	out.CostPoints, out.BalancePoints, out.FreeMocksLeft = &p.CostPoints, &p.BalancePoints, &p.FreeMocksLeft
	for _, s := range p.Subjects {
		out.Subjects = append(out.Subjects, api.MockPlanSubject{Slug: s.Slug, Name: s.Name, QuestionCount: s.QuestionCount,
			FullQuestionCount: s.FullQuestionCount, MaxScore: f32(s.MaxScore)})
	}
	return out, nil
}

func (h *handlers) StartMockExam(ctx context.Context, req api.StartMockExamRequestObject) (api.StartMockExamResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	m, err := h.mock.Start(ctx, caller(ctx), service.NewMockExam{
		ExamCode: req.Body.ExamCode, SubjectSlugs: req.Body.SubjectSlugs, ClientRequestID: req.Body.ClientRequestId,
		UsePoints: req.Body.UsePoints != nil && *req.Body.UsePoints, MaxPoints: req.Body.MaxPoints,
	})
	if err != nil {
		return nil, err
	}
	return api.StartMockExam201JSONResponse(toMockExam(m)), nil
}

func (h *handlers) ListMockExams(ctx context.Context, req api.ListMockExamsRequestObject) (api.ListMockExamsResponseObject, error) {
	limit, cursor := 0, ""
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	rows, next, err := h.mock.List(ctx, caller(ctx), limit, cursor)
	if err != nil {
		return nil, err
	}
	body := api.MockExamList{Data: make([]api.MockExamSummary, 0, len(rows))}
	for _, r := range rows {
		names := r.SubjectNames
		if names == nil {
			names = []string{}
		}
		body.Data = append(body.Data, api.MockExamSummary{
			Id: r.ID, Status: api.MockStatus(r.Status), Mode: api.MockMode(r.Mode), ExamCode: r.ExamCode, SubjectNames: names,
			QuestionCount: r.QuestionCount, StartedAt: r.StartedAt, DeadlineAt: r.DeadlineAt, SubmittedAt: r.SubmittedAt,
			CorrectCount: r.CorrectCount, Score: f32p(r.Score), MaxScore: f32p(r.MaxScore),
		})
	}
	if next != "" {
		body.NextCursor = &next
	}
	return api.ListMockExams200JSONResponse(body), nil
}

func (h *handlers) GetMockExam(ctx context.Context, req api.GetMockExamRequestObject) (api.GetMockExamResponseObject, error) {
	m, err := h.mock.Get(ctx, caller(ctx), req.MockId)
	if err != nil {
		return nil, err
	}
	return api.GetMockExam200JSONResponse(toMockExam(m)), nil
}

func (h *handlers) SaveMockAnswers(ctx context.Context, req api.SaveMockAnswersRequestObject) (api.SaveMockAnswersResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	answers := make([]service.MockAnswer, 0, len(req.Body.Answers))
	for _, a := range req.Body.Answers {
		sa := service.MockAnswer{QuestionID: a.QuestionId, OptionID: a.OptionId, Version: a.Version}
		if a.TimeSpentMs != nil {
			sa.TimeSpentMs = *a.TimeSpentMs
		}
		answers = append(answers, sa)
	}
	r, err := h.mock.Save(ctx, caller(ctx), req.MockId, answers)
	if err != nil {
		return nil, err
	}
	return api.SaveMockAnswers200JSONResponse{AnsweredCount: r.AnsweredCount, RemainingSeconds: r.RemainingSeconds, ServerTime: r.ServerTime}, nil
}

func (h *handlers) SubmitMockExam(ctx context.Context, req api.SubmitMockExamRequestObject) (api.SubmitMockExamResponseObject, error) {
	m, err := h.mock.Submit(ctx, caller(ctx), req.MockId)
	if err != nil {
		return nil, err
	}
	return api.SubmitMockExam200JSONResponse(toMockExam(m)), nil
}

func toMockExam(m service.MockExam) api.MockExam {
	out := api.MockExam{
		Id: m.ID, Status: api.MockStatus(m.Status), Mode: api.MockMode(m.Mode), ExamCode: m.ExamCode, Shortened: m.Shortened,
		DurationSeconds: m.DurationSeconds, FullDurationSeconds: m.FullDurationSeconds,
		StartedAt: m.StartedAt, DeadlineAt: m.DeadlineAt, ServerTime: m.ServerTime, RemainingSeconds: m.RemainingSeconds,
		SubmittedAt: m.SubmittedAt, TimeUsedSeconds: m.TimeUsedSeconds,
		QuestionCount: m.QuestionCount, AnsweredCount: m.AnsweredCount, CorrectCount: m.CorrectCount,
		Score: f32p(m.Score), MaxScore: f32(m.MaxScore),
		Subjects:  make([]api.MockSubject, 0, len(m.Subjects)),
		Questions: make([]api.MockQuestion, 0, len(m.Questions)),
		Passages:  make([]api.Passage, 0, len(m.Passages)),
		Topics:    make([]api.TopicScore, 0, len(m.Topics)),
	}
	if m.PointsCharged > 0 {
		out.PointsCharged = &m.PointsCharged
	}
	for _, s := range m.Subjects {
		out.Subjects = append(out.Subjects, api.MockSubject{
			Slug: s.Slug, Name: s.Name, QuestionCount: s.QuestionCount, FullQuestionCount: s.FullQuestionCount,
			FirstPosition: s.FirstPosition, AnsweredCount: s.AnsweredCount, MaxScore: f32(s.MaxScore),
			CorrectCount: s.CorrectCount, Score: f32p(s.Score),
		})
	}
	for _, p := range m.Passages {
		out.Passages = append(out.Passages, api.Passage{Id: p.ID, Title: p.Title, Body: p.Body, Lang: p.Lang, Dir: api.Direction(p.Dir)})
	}
	for _, t := range m.Topics {
		out.Topics = append(out.Topics, api.TopicScore{TopicId: t.TopicID, Name: t.Name, Total: t.Total, Answered: t.Answered, Correct: t.Correct})
	}
	for _, q := range m.Questions {
		aq := api.MockQuestion{
			Id: q.ID, Position: q.Position, SubjectSlug: q.SubjectSlug, TopicId: q.TopicID, TopicName: q.TopicName,
			Stem: q.Stem, Lang: q.Lang, Dir: api.Direction(q.Dir), PassageId: q.PassageID, IsSample: q.IsSample,
			SelectedOptionId: q.SelectedOptionID, Version: q.Version,
			Options: make([]api.PracticeOption, 0, len(q.Options)),
		}
		if q.Image != nil {
			aq.Image = &api.QuestionImage{Url: "/v1/media/" + q.Image.MediaID.String(), Alt: q.Image.Alt, Width: q.Image.Width, Height: q.Image.Height}
		}
		for _, o := range q.Options {
			ao := api.PracticeOption{Id: o.ID, Label: o.Label, Body: o.Body, Lang: o.Lang}
			if o.Dir != nil {
				d := api.Direction(*o.Dir)
				ao.Dir = &d
			}
			aq.Options = append(aq.Options, ao)
		}
		if q.Key != nil {
			aq.Key = &api.MockKey{CorrectOptionId: q.Key.CorrectOptionID, IsCorrect: q.Key.IsCorrect, Explanation: q.Key.Explanation}
		}
		out.Questions = append(out.Questions, aq)
	}
	return out
}
