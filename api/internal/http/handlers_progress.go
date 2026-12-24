package http

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// ProgressService is what the dashboard handler calls.
type ProgressService interface {
	Get(ctx context.Context, who auth.Identity) (service.ProgressReport, error)
}

func (h *handlers) GetProgress(ctx context.Context, _ api.GetProgressRequestObject) (api.GetProgressResponseObject, error) {
	who, ok := auth.FromContext(ctx)
	if !ok {
		return nil, errUnauthenticated
	}
	p, err := h.progress.Get(ctx, who)
	if err != nil {
		return nil, err
	}
	return api.GetProgress200JSONResponse(toProgress(p)), nil
}

func toProgress(p service.ProgressReport) api.Progress {
	out := api.Progress{
		Subjects:    make([]api.SubjectProgress, 0, len(p.Subjects)),
		WeakTopics:  make([]api.WeakTopic, 0, len(p.WeakTopics)),
		RecentMocks: make([]api.MockScore, 0, len(p.RecentMocks)),
		Next:        toNextStep(p.Next),
	}
	out.Totals.QuestionsAnswered = p.Totals.QuestionsAnswered
	out.Totals.CorrectAnswers = p.Totals.CorrectAnswers
	out.Totals.PracticeSetsFinished = p.Totals.PracticeSetsFinished
	out.Totals.MockExamsFinished = p.Totals.MockExamsFinished
	out.Streak.CurrentDays = p.Streak.Current
	out.Streak.LongestDays = p.Streak.Longest
	out.Streak.AnsweredToday = p.Streak.AnsweredToday
	out.Activity = make([]struct {
		Day               openapi_types.Date `json:"day"`
		QuestionsAnswered int                `json:"questionsAnswered"`
	}, 0, len(p.Activity))
	for _, d := range p.Activity {
		out.Activity = append(out.Activity, struct {
			Day               openapi_types.Date `json:"day"`
			QuestionsAnswered int                `json:"questionsAnswered"`
		}{Day: openapi_types.Date{Time: d.Day}, QuestionsAnswered: d.Answered})
	}
	for _, s := range p.Subjects {
		out.Subjects = append(out.Subjects, api.SubjectProgress{
			ExamCode: s.ExamCode, SubjectSlug: s.SubjectSlug, SubjectName: s.SubjectName,
			Attempted: s.Attempted, Correct: s.Correct, Missed: s.Missed, LastPractisedAt: s.LastPractisedAt,
		})
	}
	for _, t := range p.WeakTopics {
		out.WeakTopics = append(out.WeakTopics, api.WeakTopic{
			TopicId: t.TopicID, TopicName: t.TopicName, ExamCode: t.ExamCode, SubjectSlug: t.SubjectSlug, SubjectName: t.SubjectName,
			Attempted: t.Attempted, Correct: t.Correct,
		})
	}
	for _, m := range p.RecentMocks {
		names := m.SubjectNames
		if names == nil {
			names = []string{}
		}
		out.RecentMocks = append(out.RecentMocks, api.MockScore{
			Id: m.ID, Mode: api.MockMode(m.Mode), ExamCode: m.ExamCode, SubjectNames: names,
			Score: f32(m.Score), MaxScore: f32(m.MaxScore), FinishedAt: m.FinishedAt,
		})
	}
	return out
}

func toNextStep(n service.NextStep) api.NextStep {
	out := api.NextStep{Kind: api.NextStepKind(n.Kind), MockId: n.MockID, SetId: n.SetID, TopicId: n.TopicID}
	text := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	out.ExamCode, out.SubjectSlug, out.SubjectName, out.TopicName = text(n.ExamCode), text(n.SubjectSlug), text(n.SubjectName), text(n.TopicName)
	if n.Count > 0 {
		out.Count = &n.Count
	}
	return out
}
