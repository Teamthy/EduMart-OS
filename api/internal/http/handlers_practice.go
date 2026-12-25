package http

import (
	"bytes"
	"context"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

// PracticeService is what the practice handlers call.
type PracticeService interface {
	StartGuestSession(ctx context.Context) (service.GuestSession, error)
	ClaimGuest(ctx context.Context, c service.Caller, token string) (int, error)
	Create(ctx context.Context, c service.Caller, n service.NewPracticeSet) (service.PracticeSet, error)
	Get(ctx context.Context, c service.Caller, id uuid.UUID) (service.PracticeSet, error)
	List(ctx context.Context, c service.Caller, status string, limit int, cursor string) ([]service.PracticeSetSummary, string, error)
	Answer(ctx context.Context, c service.Caller, setID, questionID, optionID uuid.UUID, timeSpentMs int) (service.AnswerResult, error)
	Finish(ctx context.Context, c service.Caller, id uuid.UUID) (service.PracticeSet, error)
	StudyBank(ctx context.Context, c service.Caller, examCode, subjectSlug string) (missed, bookmarked int, err error)
	DownloadOptions(ctx context.Context, c service.Caller) (allowed bool, options []service.DownloadOption, err error)
	Downloads(ctx context.Context, c service.Caller) ([]service.Download, error)
	CreateDownload(ctx context.Context, c service.Caller, n service.NewPracticeSet) (service.DownloadContent, error)
	DownloadContent(ctx context.Context, c service.Caller, id uuid.UUID) (service.DownloadContent, error)
	SyncOffline(ctx context.Context, c service.Caller, results []service.OfflineResult) ([]service.SyncOutcome, error)
	SetBookmark(ctx context.Context, c service.Caller, questionID uuid.UUID, saved bool) error
}

// MediaService is what the media handler calls.
type MediaService interface {
	Get(ctx context.Context, id uuid.UUID) (service.MediaFile, error)
}

type guestTokenKey struct{}

// caller reads who the middleware let through: a verified student, or a guest token that the
// service still has to check.
func caller(ctx context.Context) service.Caller {
	if id, ok := auth.FromContext(ctx); ok {
		return service.Caller{Identity: &id}
	}
	token, _ := ctx.Value(guestTokenKey{}).(string)
	return service.Caller{GuestToken: token}
}

var errBodyRequired = &service.Error{Code: service.CodeBadRequest, Message: "A request body is required."}

func (h *handlers) CreateGuestSession(ctx context.Context, _ api.CreateGuestSessionRequestObject) (api.CreateGuestSessionResponseObject, error) {
	g, err := h.practice.StartGuestSession(ctx)
	if err != nil {
		return nil, err
	}
	return api.CreateGuestSession201JSONResponse{Token: g.Token, ExpiresAt: g.ExpiresAt}, nil
}

func (h *handlers) ClaimGuestSession(ctx context.Context, req api.ClaimGuestSessionRequestObject) (api.ClaimGuestSessionResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	n, err := h.practice.ClaimGuest(ctx, caller(ctx), req.Body.Token)
	if err != nil {
		return nil, err
	}
	return api.ClaimGuestSession200JSONResponse{ClaimedSets: n}, nil
}

func (h *handlers) CreatePracticeSet(ctx context.Context, req api.CreatePracticeSetRequestObject) (api.CreatePracticeSetResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	n := service.NewPracticeSet{
		ExamCode: req.Body.ExamCode, SubjectSlug: req.Body.SubjectSlug, Year: req.Body.Year,
		Count: req.Body.Count, ClientRequestID: req.Body.ClientRequestId,
		UsePoints: req.Body.UsePoints != nil && *req.Body.UsePoints, MaxPoints: req.Body.MaxPoints,
	}
	if req.Body.TopicIds != nil {
		n.TopicIDs = *req.Body.TopicIds
	}
	if req.Body.Source != nil {
		n.Source = string(*req.Body.Source)
	}
	set, err := h.practice.Create(ctx, caller(ctx), n)
	if err != nil {
		return nil, err
	}
	return api.CreatePracticeSet201JSONResponse(toPracticeSet(set)), nil
}

func (h *handlers) ListPracticeSets(ctx context.Context, req api.ListPracticeSetsRequestObject) (api.ListPracticeSetsResponseObject, error) {
	status, limit, cursor := "", 0, ""
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	sets, next, err := h.practice.List(ctx, caller(ctx), status, limit, cursor)
	if err != nil {
		return nil, err
	}
	body := api.PracticeSetList{Data: make([]api.PracticeSetSummary, 0, len(sets))}
	for _, s := range sets {
		body.Data = append(body.Data, api.PracticeSetSummary{
			Id: s.ID, Status: api.PracticeSetStatus(s.Status), ExamCode: s.ExamCode, SubjectSlug: s.SubjectSlug, SubjectName: s.SubjectName,
			QuestionCount: s.QuestionCount, AnsweredCount: s.AnsweredCount, CorrectCount: s.CorrectCount,
			StartedAt: s.StartedAt, FinishedAt: s.FinishedAt,
		})
	}
	if next != "" {
		body.NextCursor = &next
	}
	return api.ListPracticeSets200JSONResponse(body), nil
}

func (h *handlers) GetPracticeSet(ctx context.Context, req api.GetPracticeSetRequestObject) (api.GetPracticeSetResponseObject, error) {
	set, err := h.practice.Get(ctx, caller(ctx), req.SetId)
	if err != nil {
		return nil, err
	}
	return api.GetPracticeSet200JSONResponse(toPracticeSet(set)), nil
}

func (h *handlers) AnswerPracticeQuestion(ctx context.Context, req api.AnswerPracticeQuestionRequestObject) (api.AnswerPracticeQuestionResponseObject, error) {
	if req.Body == nil {
		return nil, errBodyRequired
	}
	ms := 0
	if req.Body.TimeSpentMs != nil {
		ms = *req.Body.TimeSpentMs
	}
	r, err := h.practice.Answer(ctx, caller(ctx), req.SetId, req.Body.QuestionId, req.Body.OptionId, ms)
	if err != nil {
		return nil, err
	}
	return api.AnswerPracticeQuestion200JSONResponse{
		QuestionId: r.QuestionID, Result: toResult(r.Result),
		AnsweredCount: r.AnsweredCount, CorrectCount: r.CorrectCount, QuestionCount: r.QuestionCount,
	}, nil
}

func (h *handlers) FinishPracticeSet(ctx context.Context, req api.FinishPracticeSetRequestObject) (api.FinishPracticeSetResponseObject, error) {
	set, err := h.practice.Finish(ctx, caller(ctx), req.SetId)
	if err != nil {
		return nil, err
	}
	return api.FinishPracticeSet200JSONResponse(toPracticeSet(set)), nil
}

func (h *handlers) GetStudyBank(ctx context.Context, req api.GetStudyBankRequestObject) (api.GetStudyBankResponseObject, error) {
	missed, bookmarked, err := h.practice.StudyBank(ctx, caller(ctx), req.Params.ExamCode, req.Params.SubjectSlug)
	if err != nil {
		return nil, err
	}
	return api.GetStudyBank200JSONResponse{Missed: missed, Bookmarked: bookmarked}, nil
}

func (h *handlers) PutBookmark(ctx context.Context, req api.PutBookmarkRequestObject) (api.PutBookmarkResponseObject, error) {
	if err := h.practice.SetBookmark(ctx, caller(ctx), req.QuestionId, true); err != nil {
		return nil, err
	}
	return api.PutBookmark204Response{}, nil
}

func (h *handlers) DeleteBookmark(ctx context.Context, req api.DeleteBookmarkRequestObject) (api.DeleteBookmarkResponseObject, error) {
	if err := h.practice.SetBookmark(ctx, caller(ctx), req.QuestionId, false); err != nil {
		return nil, err
	}
	return api.DeleteBookmark204Response{}, nil
}

func (h *handlers) GetMedia(ctx context.Context, req api.GetMediaRequestObject) (api.GetMediaResponseObject, error) {
	f, err := h.media.Get(ctx, req.MediaId)
	if err != nil {
		return nil, err
	}
	// An asset's bytes never change under its id, so it can be cached for good. It is loaded
	// by <img> from the web app's origin, which the default same-site policy would block.
	cache, corp := "public, max-age=31536000, immutable", "cross-origin"
	headers := api.GetMedia200ResponseHeaders{CacheControl: &cache, CrossOriginResourcePolicy: &corp}
	body, size := bytes.NewReader(f.Bytes), int64(len(f.Bytes))
	switch f.ContentType {
	case "image/svg+xml":
		return api.GetMedia200ImagesvgXmlResponse{Body: body, Headers: headers, ContentLength: size}, nil
	case "image/png":
		return api.GetMedia200ImagepngResponse{Body: body, Headers: headers, ContentLength: size}, nil
	case "image/webp":
		return api.GetMedia200ImagewebpResponse{Body: body, Headers: headers, ContentLength: size}, nil
	}
	return nil, service.NotFound("That image")
}

func toResult(r service.QuestionResult) api.QuestionResult {
	return api.QuestionResult{SelectedOptionId: r.SelectedOptionID, IsCorrect: r.IsCorrect, CorrectOptionId: r.CorrectOptionID, Explanation: r.Explanation}
}

func toPracticeSet(s service.PracticeSet) api.PracticeSet {
	out := api.PracticeSet{
		Id: s.ID, Status: api.PracticeSetStatus(s.Status), ExamCode: s.ExamCode, SubjectSlug: s.SubjectSlug, SubjectName: s.SubjectName,
		QuestionCount: s.QuestionCount, AnsweredCount: s.AnsweredCount, CorrectCount: s.CorrectCount,
		StartedAt: s.StartedAt, FinishedAt: s.FinishedAt,
		Questions: make([]api.PracticeQuestion, 0, len(s.Questions)),
		Passages:  make([]api.Passage, 0, len(s.Passages)),
		Topics:    make([]api.TopicScore, 0, len(s.Topics)),
	}
	for _, p := range s.Passages {
		out.Passages = append(out.Passages, api.Passage{Id: p.ID, Title: p.Title, Body: p.Body, Lang: p.Lang, Dir: api.Direction(p.Dir)})
	}
	for _, t := range s.Topics {
		out.Topics = append(out.Topics, api.TopicScore{TopicId: t.TopicID, Name: t.Name, Total: t.Total, Answered: t.Answered, Correct: t.Correct})
	}
	for _, q := range s.Questions {
		aq := api.PracticeQuestion{
			Id: q.ID, Position: q.Position, TopicId: q.TopicID, TopicName: q.TopicName, Stem: q.Stem, Lang: q.Lang,
			Dir: api.Direction(q.Dir), PassageId: q.PassageID, Year: q.Year, IsSample: q.IsSample, Bookmarked: q.Bookmarked,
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
		if q.Result != nil {
			r := toResult(*q.Result)
			aq.Result = &r
		}
		out.Questions = append(out.Questions, aq)
	}
	if s.ShortenedByLimit {
		out.ShortenedByLimit = &s.ShortenedByLimit
	}
	if s.PointsCharged > 0 {
		out.PointsCharged = &s.PointsCharged
	}
	return out
}
