package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Limits on offline practice.
const (
	// MaxDownloadQuestions is the most questions one download holds.
	MaxDownloadQuestions = 500
	// DownloadLifetimeDays is how long a download can be used before it must be made again.
	DownloadLifetimeDays = 30
	maxDownloadsListed   = 100
)

var (
	errNeedsTopup       = &Error{Code: CodeForbidden, Message: "Offline practice opens after your first top-up."}
	errDownloadNotFound = NotFound("That download")
	errMockRunning      = &Error{Code: CodeConflict, Message: "Finish your mock exam first. Downloads come with their answers, so they wait until it is over."}
)

// DownloadOption is something a student could download.
type DownloadOption struct {
	ExamCode, SubjectSlug, SubjectName string
	Year                               *int
	QuestionCount                      int
	EstimatedBytes                     int64
}

// Download is a set taken onto a phone.
type Download struct {
	ID                                 uuid.UUID
	ExamCode, SubjectSlug, SubjectName string
	Year                               *int
	QuestionCount                      int
	ByteSize                           int64
	Status                             string
	CreatedAt, ExpiresAt               time.Time
}

// DownloadKey is the answer to one downloaded question.
type DownloadKey struct {
	QuestionID, CorrectOptionID uuid.UUID
	Explanation                 string
}

// DownloadContent is a download with everything needed to practise it without a connection.
// It is the one thing the API sends that holds answers to questions not yet answered, which is
// why it is for practice only and never while a mock exam is running.
type DownloadContent struct {
	Download Download
	Set      PracticeSet
	Keys     []DownloadKey
}

// OfflineAnswer is an answer given on a phone. The phone does not say whether it was right.
type OfflineAnswer struct {
	QuestionID, OptionID uuid.UUID
	TimeSpentMs          int
	AnsweredAt           time.Time
}

// OfflineResult is what a phone sends back for one download. It may be sent in parts and more
// than once.
type OfflineResult struct {
	DownloadID uuid.UUID
	Answers    []OfflineAnswer
	Finished   bool
}

// SyncOutcome says what became of one OfflineResult. Found is false when the download is not
// this student's or no longer exists; the phone can then forget it.
type SyncOutcome struct {
	DownloadID                                 uuid.UUID
	Found                                      bool
	Status                                     string
	QuestionCount, AnsweredCount, CorrectCount int
}

// offlineAllowed reports whether a student may download: they have topped up at least once,
// or are staff.
func offlineAllowed(ctx context.Context, q db.Querier, profileID uuid.UUID) (bool, error) {
	paid, err := q.HasToppedUp(ctx, profileID)
	if err != nil {
		return false, fmt.Errorf("look up top-ups: %w", err)
	}
	if paid {
		return true, nil
	}
	return isStaff(ctx, q, profileID)
}

func (p *Practice) refuseDuringMock(ctx context.Context, profileID uuid.UUID) error {
	open, err := p.store.GetOpenMockForProfile(ctx, &profileID)
	switch {
	case store.NotFound(err):
		return nil
	case err != nil:
		return fmt.Errorf("look up open mock: %w", err)
	case open.DeadlineAt != nil && open.DeadlineAt.After(p.now()):
		return errMockRunning
	}
	return nil
}

// DownloadOptions lists what the student could download, and whether they may.
func (p *Practice) DownloadOptions(ctx context.Context, c Caller) (allowed bool, options []DownloadOption, err error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return false, nil, err
	}
	if allowed, err = offlineAllowed(ctx, p.store, profileID); err != nil {
		return false, nil, err
	}
	rows, err := p.store.ListDownloadOptions(ctx, profileID)
	if err != nil {
		return false, nil, fmt.Errorf("list download options: %w", err)
	}
	options = make([]DownloadOption, 0, len(rows))
	for _, r := range rows {
		options = append(options, DownloadOption{ExamCode: r.ExamCode, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
			Year: toYear(r.Year), QuestionCount: int(r.QuestionCount), EstimatedBytes: r.EstimatedBytes})
	}
	return allowed, options, nil
}

// Downloads lists the student's downloads that can still be used, newest first.
func (p *Practice) Downloads(ctx context.Context, c Caller) ([]Download, error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return nil, err
	}
	rows, err := p.store.ListDownloads(ctx, db.ListDownloadsParams{ProfileID: profileID, MaxRows: maxDownloadsListed})
	if err != nil {
		return nil, fmt.Errorf("list downloads: %w", err)
	}
	out := make([]Download, 0, len(rows))
	for _, r := range rows {
		out = append(out, Download{ID: r.ID, ExamCode: r.ExamCode, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName, Year: toYear(r.Year),
			QuestionCount: int(r.QuestionCount), ByteSize: r.ByteSize, Status: r.Status, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt})
	}
	return out, nil
}

// CreateDownload builds a set for offline use. Its questions count against the day's free ones
// and cost points past them, exactly as a set built online does. Sending the same request id
// again returns the download already made and charges nothing.
func (p *Practice) CreateDownload(ctx context.Context, c Caller, n NewPracticeSet) (DownloadContent, error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return DownloadContent{}, err
	}
	if n.Count < 1 || n.Count > MaxDownloadQuestions {
		return DownloadContent{}, Invalid(FieldError{Field: "count", Message: fmt.Sprintf("Choose between 1 and %d questions.", MaxDownloadQuestions)})
	}
	if n.ClientRequestID == nil {
		return DownloadContent{}, Invalid(FieldError{Field: "clientRequestId", Message: "Send an id for this request."})
	}
	n.Source = SourceBank
	if err := p.refuseDuringMock(ctx, profileID); err != nil {
		return DownloadContent{}, err
	}
	attemptID, err := p.store.GetAttemptByClientID(ctx, db.GetAttemptByClientIDParams{ProfileID: &profileID, ClientAttemptID: n.ClientRequestID})
	switch {
	case store.NotFound(err):
		allowed, err := offlineAllowed(ctx, p.store, profileID)
		if err != nil {
			return DownloadContent{}, err
		}
		if !allowed {
			return DownloadContent{}, errNeedsTopup
		}
		attemptID, err = p.create(ctx, owner{profileID: &profileID}, n, "offline", func(q db.Querier, id uuid.UUID, ref subjectRef, snap snapshot) error {
			raw, err := json.Marshal(snap)
			if err != nil {
				return fmt.Errorf("encode download: %w", err)
			}
			sum := sha256.Sum256(raw)
			var year *int32
			if n.Year != nil {
				y := int32(*n.Year) //nolint:gosec // bounded by the request schema
				year = &y
			}
			if err := q.InsertDownload(ctx, db.InsertDownloadParams{
				ID: uuid.New(), ProfileID: profileID, AttemptID: id, ExamSubjectID: ref.examSubjectID, Year: year,
				QuestionCount: int32(len(snap.Questions)), //nolint:gosec // at most MaxDownloadQuestions
				ByteSize:      int64(len(raw)), ContentEtag: hex.EncodeToString(sum[:]), Days: DownloadLifetimeDays,
			}); err != nil {
				return fmt.Errorf("insert download: %w", err)
			}
			return nil
		})
		if err != nil {
			return DownloadContent{}, err
		}
	case err != nil:
		return DownloadContent{}, fmt.Errorf("look up repeated request: %w", err)
	}
	id, err := p.store.GetDownloadByAttempt(ctx, attemptID)
	if store.NotFound(err) {
		return DownloadContent{}, &Error{Code: CodeConflict, Message: "This request was already used for something else."}
	}
	if err != nil {
		return DownloadContent{}, fmt.Errorf("get download: %w", err)
	}
	return p.downloadContent(ctx, profileID, id)
}

// DownloadContent returns a download's questions and answers again, for a phone whose first
// reply was lost. Expired and removed downloads are gone.
func (p *Practice) DownloadContent(ctx context.Context, c Caller, id uuid.UUID) (DownloadContent, error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return DownloadContent{}, err
	}
	if err := p.refuseDuringMock(ctx, profileID); err != nil {
		return DownloadContent{}, err
	}
	return p.downloadContent(ctx, profileID, id)
}

func (p *Practice) downloadContent(ctx context.Context, profileID, id uuid.UUID) (DownloadContent, error) {
	d, err := p.store.GetDownload(ctx, db.GetDownloadParams{ID: id, ProfileID: profileID})
	if store.NotFound(err) || err == nil && !d.IsLive {
		return DownloadContent{}, errDownloadNotFound
	}
	if err != nil {
		return DownloadContent{}, fmt.Errorf("get download: %w", err)
	}
	o := owner{profileID: &profileID}
	set, err := p.load(ctx, p.store, o, d.AttemptID)
	if err != nil {
		return DownloadContent{}, err
	}
	_, snap, err := open(ctx, p.store, o, d.AttemptID, false)
	if err != nil {
		return DownloadContent{}, err
	}
	out := DownloadContent{Set: set, Keys: make([]DownloadKey, 0, len(snap.Questions)), Download: Download{
		ID: d.ID, ExamCode: set.ExamCode, SubjectSlug: set.SubjectSlug, SubjectName: set.SubjectName, Year: toYear(d.Year),
		QuestionCount: int(d.QuestionCount), ByteSize: d.ByteSize, Status: set.Status, CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt,
	}}
	for _, q := range snap.Questions {
		out.Keys = append(out.Keys, DownloadKey{QuestionID: q.ID, CorrectOptionID: q.CorrectOptionID, Explanation: q.Explanation})
	}
	return out, nil
}

// SyncOffline takes in results from a phone. Each download is saved on its own, so one that
// cannot be taken does not hold up the rest. Results are accepted after a download expires,
// because the practice was done before. Anything repeated changes nothing.
func (p *Practice) SyncOffline(ctx context.Context, c Caller, results []OfflineResult) ([]SyncOutcome, error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]SyncOutcome, 0, len(results))
	for _, r := range results {
		o, err := p.syncOne(ctx, profileID, r)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, nil
}

func (p *Practice) syncOne(ctx context.Context, profileID uuid.UUID, r OfflineResult) (SyncOutcome, error) {
	out := SyncOutcome{DownloadID: r.DownloadID}
	d, err := p.store.GetDownload(ctx, db.GetDownloadParams{ID: r.DownloadID, ProfileID: profileID})
	if store.NotFound(err) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("get download: %w", err)
	}
	o := owner{profileID: &profileID}
	err = p.store.InTx(ctx, func(q db.Querier) error {
		a, snap, err := open(ctx, q, o, d.AttemptID, true)
		if err != nil {
			return err
		}
		if a.Status == "in_progress" {
			questions := make(map[uuid.UUID]snapQuestion, len(snap.Questions))
			for _, sq := range snap.Questions {
				questions[sq.ID] = sq
			}
			perDay := map[string]int32{}
			for _, ans := range r.Answers {
				sq, ok := questions[ans.QuestionID]
				if !ok || !hasOption(sq, ans.OptionID) {
					continue // not something this set could have produced
				}
				// The phone's clock may be wrong: the answer came after the download and before now.
				at := ans.AnsweredAt
				if at.Before(d.CreatedAt) {
					at = d.CreatedAt
				}
				if now := p.now(); at.After(now) {
					at = now
				}
				correct := ans.OptionID == sq.CorrectOptionID
				n, err := q.RecordOfflineAnswer(ctx, db.RecordOfflineAnswerParams{
					AttemptID: d.AttemptID, QuestionID: sq.ID, OptionID: ans.OptionID, IsCorrect: correct,
					TimeSpentMs: int32(ans.TimeSpentMs), //nolint:gosec // bounded by the request schema
					AnsweredAt:  at,
				})
				if err != nil {
					return fmt.Errorf("record offline answer: %w", err)
				}
				if n == 0 {
					continue // sent before
				}
				perDay[at.In(lagos).Format(time.DateOnly)]++
				if err := learn(ctx, q, profileID, sq.TopicID, sq.ID, correct); err != nil {
					return err
				}
			}
			for day, n := range perDay {
				if err := q.AddAnsweredOn(ctx, db.AddAnsweredOnParams{ProfileID: profileID, Day: day, Answered: n}); err != nil {
					return fmt.Errorf("record usage: %w", err)
				}
			}
			if r.Finished {
				if err := q.FinishAttempt(ctx, d.AttemptID); err != nil {
					return fmt.Errorf("finish set: %w", err)
				}
				if err := q.SetAttemptSubjectScore(ctx, d.AttemptID); err != nil {
					return fmt.Errorf("score set subject: %w", err)
				}
			}
		}
		set, err := p.load(ctx, q, o, d.AttemptID)
		if err != nil {
			return err
		}
		out.Found, out.Status = true, set.Status
		out.QuestionCount, out.AnsweredCount, out.CorrectCount = set.QuestionCount, set.AnsweredCount, set.CorrectCount
		return nil
	})
	return out, err
}

func hasOption(q snapQuestion, id uuid.UUID) bool {
	for _, o := range q.Options {
		if o.ID == id {
			return true
		}
	}
	return false
}

func toYear(y *int32) *int {
	if y == nil {
		return nil
	}
	v := int(*y)
	return &v
}
