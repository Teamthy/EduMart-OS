package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Mock exam modes.
const (
	// MockSitting is the whole exam as it is sat: several subjects on one clock.
	MockSitting = "sitting"
	// MockSubject is one subject's paper on its own.
	MockSubject = "subject"
)

const (
	// mockGrace is how long after the deadline a save or submit already on its way is still
	// accepted. It covers a slow network, not extra thinking time: the client stops at zero.
	mockGrace = 5 * time.Second
	// MaxMockAnswersPerSave bounds one save request.
	MaxMockAnswersPerSave = 200
	maxMockSubjects       = 9
)

// examScoring is the part of exam_configs.scoring the engine understands.
type examScoring struct {
	PerSubjectMax    float64 `json:"per_subject_max"`
	TotalMax         float64 `json:"total_max"`
	MarksPerQuestion float64 `json:"marks_per_question"`
	SittingSubjects  int     `json:"sitting_subjects"`
}

// The mock snapshot is the exam as it was set, keys included. Like a practice snapshot it is
// stored with the attempt and never sent to a client; mockView decides what leaves.
type mockSnapshot struct {
	Version             int           `json:"v"`
	Kind                string        `json:"kind"`
	Mode                string        `json:"mode"`
	ExamCode            string        `json:"examCode"`
	DurationSeconds     int           `json:"durationSeconds"`
	FullDurationSeconds int           `json:"fullDurationSeconds"`
	Subjects            []mockSubject `json:"subjects"`
	Passages            []Passage     `json:"passages"`
	// PointsCharged is what starting the exam cost; zero for the free one.
	PointsCharged int64 `json:"pointsCharged,omitempty"`
}

type mockSubject struct {
	ExamSubjectID     uuid.UUID      `json:"examSubjectId"`
	Slug              string         `json:"slug"`
	Name              string         `json:"name"`
	ConfigVersion     int            `json:"configVersion"`
	FullQuestionCount int            `json:"fullQuestionCount"`
	MaxScore          float64        `json:"maxScore"`
	Questions         []snapQuestion `json:"questions"`
}

// NewMockExam is a request to start, or to price up, a mock exam.
type NewMockExam struct {
	ExamCode        string
	SubjectSlugs    []string
	ClientRequestID *uuid.UUID
	// UsePoints says the student agreed to pay for an exam that is not free.
	UsePoints bool
	// MaxPoints is the most they agreed to, or nil for no limit of their own.
	MaxPoints *int64
}

// MockPlanSubject is one subject of a planned mock.
type MockPlanSubject struct {
	Slug, Name                       string
	QuestionCount, FullQuestionCount int
	MaxScore                         float64
}

// MockPlan says what a mock would contain before the student commits to it.
type MockPlan struct {
	Mode                                 string
	ExamCode                             string
	Subjects                             []MockPlanSubject
	QuestionCount, FullQuestionCount     int
	DurationSeconds, FullDurationSeconds int
	MaxScore                             float64
	// Shortened is true when the bank holds fewer questions than the real format asks for.
	Shortened bool
	// CostPoints is what starting this exam would cost the caller now: zero while a free
	// mock exam is left. BalancePoints is what they hold.
	CostPoints, BalancePoints int64
	FreeMocksLeft             int
}

// MockKey is what a student learns about a question once the exam is scored.
type MockKey struct {
	CorrectOptionID uuid.UUID
	IsCorrect       bool
	Explanation     string
}

// MockQuestion is a question as sent to the student sitting the exam.
type MockQuestion struct {
	ID               uuid.UUID
	Position         int
	SubjectSlug      string
	TopicID          uuid.UUID
	TopicName        string
	Stem             string
	Lang, Dir        string
	PassageID        *uuid.UUID
	Image            *QuestionImage
	IsSample         bool
	Options          []PracticeOption
	SelectedOptionID *uuid.UUID
	Version          int
	// Key is nil until the exam has been submitted.
	Key *MockKey
}

// MockSubjectView is one subject of a mock, with its score once there is one.
type MockSubjectView struct {
	Slug, Name                       string
	QuestionCount, FullQuestionCount int
	FirstPosition                    int
	AnsweredCount                    int
	CorrectCount                     *int
	Score                            *float64
	MaxScore                         float64
}

// MockExam is a mock exam as sent to its owner.
type MockExam struct {
	// PointsCharged is what starting the exam cost its owner; zero for the free one.
	PointsCharged                        int64
	ID                                   uuid.UUID
	Status                               string
	Mode                                 string
	ExamCode                             string
	Shortened                            bool
	DurationSeconds, FullDurationSeconds int
	StartedAt, DeadlineAt, ServerTime    time.Time
	RemainingSeconds                     int
	SubmittedAt                          *time.Time
	TimeUsedSeconds                      *int
	QuestionCount, AnsweredCount         int
	CorrectCount                         *int
	Score                                *float64
	MaxScore                             float64
	Subjects                             []MockSubjectView
	Questions                            []MockQuestion
	Passages                             []Passage
	// Topics is filled only after submission.
	Topics []TopicScore
}

// MockExamSummary is one row of the student's mock history.
type MockExamSummary struct {
	ID                    uuid.UUID
	Status, Mode          string
	ExamCode              string
	SubjectNames          []string
	QuestionCount         int
	StartedAt, DeadlineAt time.Time
	SubmittedAt           *time.Time
	CorrectCount          *int
	Score                 *float64
	MaxScore              *float64
}

// MockAnswer is one answer to save. OptionID nil clears the answer.
type MockAnswer struct {
	QuestionID  uuid.UUID
	OptionID    *uuid.UUID
	Version     int
	TimeSpentMs int
}

// MockSaveResult is the reply to a save.
type MockSaveResult struct {
	AnsweredCount    int
	RemainingSeconds int
	ServerTime       time.Time
}

// Mock runs timed mock exams. The clock is the database's: the deadline is set from it when
// the exam starts and every later check compares against it, so nothing a device says about
// the time matters.
type Mock struct {
	store    PracticeStore
	profiles ProfileResolver
	practice *Practice
}

// NewMock builds the service.
func NewMock(s PracticeStore, p ProfileResolver) *Mock {
	return &Mock{store: s, profiles: p, practice: NewPractice(s, p)}
}

var (
	errMockNotFound = NotFound("That mock exam")
	errMockOpen     = &Error{Code: CodeConflict, Message: "You already have a mock exam in progress. Finish it before starting another."}
	errMockOver     = &Error{Code: CodeConflict, Message: "Time is up. Your exam has been submitted."}
	errMockDone     = &Error{Code: CodeConflict, Message: "This mock exam has already been submitted."}
)

func (m *Mock) student(ctx context.Context, c Caller) (uuid.UUID, error) {
	if c.Identity == nil {
		return uuid.Nil, errStudentsOnly
	}
	prof, err := m.profiles.Current(ctx, *c.Identity)
	if err != nil {
		return uuid.Nil, err
	}
	return prof.ID, nil
}

type plannedSubject struct {
	ref       subjectRef
	version   int
	fullCount int
	fullSecs  int
	scoring   examScoring
}

type planned struct {
	mode     string
	examID   uuid.UUID
	examCode string
	subjects []plannedSubject
	fullSecs int
}

func decodeScoring(raw json.RawMessage) examScoring {
	var s examScoring
	// An unreadable scoring object falls back to one mark per question.
	_ = json.Unmarshal(raw, &s)
	return s
}

// plan checks the choice of subjects against the exam's format and works out the full-length
// paper for each.
func (m *Mock) plan(ctx context.Context, n NewMockExam) (planned, error) {
	if len(n.SubjectSlugs) == 0 || len(n.SubjectSlugs) > maxMockSubjects {
		return planned{}, Invalid(FieldError{Field: "subjectSlugs", Message: "Choose the subjects for this mock exam."})
	}
	e, err := m.store.GetActiveExamByCode(ctx, n.ExamCode)
	if store.NotFound(err) {
		return planned{}, Invalid(FieldError{Field: "examCode", Message: "That exam does not exist."})
	}
	if err != nil {
		return planned{}, fmt.Errorf("get exam %q: %w", n.ExamCode, err)
	}
	def, err := m.store.GetActiveExamConfig(ctx, db.GetActiveExamConfigParams{ExamID: e.ID})
	if store.NotFound(err) {
		return planned{}, Invalid(FieldError{Field: "examCode", Message: "Mock exams are not available for this exam yet."})
	}
	if err != nil {
		return planned{}, fmt.Errorf("get format of %q: %w", n.ExamCode, err)
	}
	defScoring := decodeScoring(def.Scoring)
	sittingSize := defScoring.SittingSubjects
	if sittingSize == 0 && defScoring.PerSubjectMax > 0 {
		sittingSize = int(math.Round(defScoring.TotalMax / defScoring.PerSubjectMax))
	}

	out := planned{examID: e.ID, examCode: e.Code, mode: MockSubject}
	seen := map[string]bool{}
	for _, slug := range n.SubjectSlugs {
		if seen[slug] {
			return planned{}, Invalid(FieldError{Field: "subjectSlugs", Message: "Each subject can be chosen once."})
		}
		seen[slug] = true
	}
	if len(n.SubjectSlugs) > 1 {
		if def.DurationScope != "sitting" {
			return planned{}, Invalid(FieldError{Field: "subjectSlugs", Message: "This exam is sat one subject at a time. Choose one subject."})
		}
		if len(n.SubjectSlugs) != sittingSize {
			return planned{}, Invalid(FieldError{Field: "subjectSlugs", Message: fmt.Sprintf("Choose one subject, or %d for a full sitting.", sittingSize)})
		}
		compulsory, err := m.store.ListCompulsorySubjectSlugs(ctx, e.ID)
		if err != nil {
			return planned{}, fmt.Errorf("list compulsory subjects: %w", err)
		}
		for _, slug := range compulsory {
			if !seen[slug] {
				return planned{}, Invalid(FieldError{Field: "subjectSlugs", Message: "A full sitting must include the compulsory subject."})
			}
		}
		out.mode = MockSitting
		out.fullSecs = int(def.DurationSeconds)
	}

	for _, slug := range n.SubjectSlugs {
		ref, err := m.practice.subject(ctx, e.Code, slug)
		if err != nil {
			var se *Error
			if errors.As(err, &se) {
				return planned{}, Invalid(FieldError{Field: "subjectSlugs", Message: "One of those subjects is not offered in this exam."})
			}
			return planned{}, err
		}
		cfg, err := m.store.GetActiveExamConfig(ctx, db.GetActiveExamConfigParams{ExamID: e.ID, ExamSubjectID: &ref.examSubjectID})
		if err != nil {
			return planned{}, fmt.Errorf("get format of %q: %w", slug, err)
		}
		ps := plannedSubject{ref: ref, version: int(cfg.Version), fullCount: int(cfg.QuestionCount), scoring: decodeScoring(cfg.Scoring)}
		switch {
		case out.mode == MockSitting:
			// The sitting's clock is shared; no subject has time of its own.
		case def.DurationScope == "sitting":
			// One subject of an exam sat in one sitting gets its share of that sitting's time.
			ps.fullSecs = int(math.Ceil(float64(def.DurationSeconds) * float64(cfg.QuestionCount) / float64(def.QuestionCount)))
		default:
			ps.fullSecs = int(cfg.DurationSeconds)
		}
		if out.mode == MockSubject {
			out.fullSecs = ps.fullSecs
		}
		out.subjects = append(out.subjects, ps)
	}
	return out, nil
}

// scaledDuration shrinks the clock in proportion when fewer questions could be drawn than the
// format asks for, rounded up to a whole minute.
func scaledDuration(fullSecs, drawn, full int) int {
	if drawn >= full || full == 0 {
		return fullSecs
	}
	secs := float64(fullSecs) * float64(drawn) / float64(full)
	return max(60, int(math.Ceil(secs/60))*60)
}

func subjectMax(s examScoring, drawn int) float64 {
	if s.PerSubjectMax > 0 {
		return s.PerSubjectMax
	}
	marks := s.MarksPerQuestion
	if marks <= 0 {
		marks = 1
	}
	return marks * float64(drawn)
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func numeric(v float64) pgtype.Numeric {
	var n pgtype.Numeric
	// Scan of a plain decimal string cannot fail.
	_ = n.Scan(strconv.FormatFloat(round2(v), 'f', 2, 64))
	return n
}

func floatPtr(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

// draw picks the questions for every subject of a plan and builds the snapshot.
func (m *Mock) draw(ctx context.Context, profileID *uuid.UUID, p planned) (mockSnapshot, error) {
	snap := mockSnapshot{Version: 1, Kind: "mock", Mode: p.mode, ExamCode: p.examCode, FullDurationSeconds: p.fullSecs, Passages: []Passage{}}
	drawn, full := 0, 0
	for _, ps := range p.subjects {
		ids, err := m.store.PickBankQuestionIDs(ctx, db.PickBankQuestionIDsParams{
			SubjectID: ps.ref.subjectID, ExamID: &p.examID, TopicIds: []uuid.UUID{}, ProfileID: profileID,
			MaxRows: int32(ps.fullCount), //nolint:gosec // a format's question count is small
		})
		if err != nil {
			return snap, fmt.Errorf("pick questions for %s: %w", ps.ref.slug, err)
		}
		if len(ids) == 0 {
			return snap, Invalid(FieldError{Field: "subjectSlugs", Message: fmt.Sprintf("There are no questions for %s yet.", ps.ref.name)})
		}
		part, err := m.practice.buildSnapshot(ctx, ps.ref, "mock", ids)
		if err != nil {
			return snap, err
		}
		snap.Subjects = append(snap.Subjects, mockSubject{
			ExamSubjectID: ps.ref.examSubjectID, Slug: ps.ref.slug, Name: ps.ref.name, ConfigVersion: ps.version,
			FullQuestionCount: ps.fullCount, MaxScore: subjectMax(ps.scoring, len(part.Questions)), Questions: part.Questions,
		})
		snap.Passages = append(snap.Passages, part.Passages...)
		drawn += len(part.Questions)
		full += ps.fullCount
	}
	snap.DurationSeconds = scaledDuration(p.fullSecs, drawn, full)
	return snap, nil
}

func planOf(snap mockSnapshot) MockPlan {
	out := MockPlan{Mode: snap.Mode, ExamCode: snap.ExamCode, DurationSeconds: snap.DurationSeconds, FullDurationSeconds: snap.FullDurationSeconds}
	for _, s := range snap.Subjects {
		out.Subjects = append(out.Subjects, MockPlanSubject{Slug: s.Slug, Name: s.Name, QuestionCount: len(s.Questions), FullQuestionCount: s.FullQuestionCount, MaxScore: s.MaxScore})
		out.QuestionCount += len(s.Questions)
		out.FullQuestionCount += s.FullQuestionCount
		out.MaxScore += s.MaxScore
	}
	out.Shortened = out.QuestionCount < out.FullQuestionCount
	return out
}

// Plan says what a mock with these subjects would contain, without starting one.
func (m *Mock) Plan(ctx context.Context, c Caller, n NewMockExam) (MockPlan, error) {
	profileID, err := m.student(ctx, c)
	if err != nil {
		return MockPlan{}, err
	}
	p, err := m.plan(ctx, n)
	if err != nil {
		return MockPlan{}, err
	}
	snap, err := m.draw(ctx, &profileID, p)
	if err != nil {
		return MockPlan{}, err
	}
	out := planOf(snap)
	quote, err := quoteMock(ctx, m.store, profileID, snap.Mode)
	if err != nil {
		return MockPlan{}, err
	}
	out.CostPoints, out.FreeMocksLeft = quote.Cost, quote.FreeMocksLeft
	if out.BalancePoints, err = m.store.GetWalletBalance(ctx, profileID); err != nil {
		return MockPlan{}, fmt.Errorf("get wallet balance: %w", err)
	}
	return out, nil
}

// Start sets the paper and starts the clock.
func (m *Mock) Start(ctx context.Context, c Caller, n NewMockExam) (MockExam, error) {
	profileID, err := m.student(ctx, c)
	if err != nil {
		return MockExam{}, err
	}
	if n.ClientRequestID != nil {
		if id, err := m.store.GetAttemptByClientID(ctx, db.GetAttemptByClientIDParams{ProfileID: &profileID, ClientAttemptID: n.ClientRequestID}); err == nil {
			return m.Get(ctx, c, id)
		} else if !store.NotFound(err) {
			return MockExam{}, fmt.Errorf("look up repeated request: %w", err)
		}
	}
	p, err := m.plan(ctx, n)
	if err != nil {
		return MockExam{}, err
	}
	// An exam whose time ran out while the student was away is closed first, so it cannot
	// block a new one.
	if open, err := m.store.GetOpenMockForProfile(ctx, &profileID); err == nil {
		if _, err := m.Get(ctx, c, open.ID); err != nil {
			return MockExam{}, err
		}
	} else if !store.NotFound(err) {
		return MockExam{}, fmt.Errorf("look up open mock: %w", err)
	}
	snap, err := m.draw(ctx, &profileID, p)
	if err != nil {
		return MockExam{}, err
	}
	total := 0
	for _, s := range snap.Subjects {
		total += len(s.Questions)
	}

	var row db.InsertMockAttemptRow
	err = m.store.InTx(ctx, func(q db.Querier) error {
		// The free mock exam, or the charge for another, is decided here under a lock, and
		// the charge is made in this transaction: if the exam is not created nothing is paid.
		cost, err := reserveMock(ctx, q, profileID, snap.Mode, n.UsePoints, n.MaxPoints)
		if err != nil {
			return err
		}
		snap.PointsCharged = cost
		raw, err := json.Marshal(snap)
		if err != nil {
			return fmt.Errorf("encode snapshot: %w", err)
		}
		row, err = q.InsertMockAttempt(ctx, db.InsertMockAttemptParams{
			ProfileID: &profileID, ExamID: p.examID, Snapshot: raw, ClientAttemptID: n.ClientRequestID,
			QuestionCount:   int32(total),                //nolint:gosec // bounded by the formats
			DurationSeconds: int32(snap.DurationSeconds), //nolint:gosec // bounded by the formats
		})
		if err != nil {
			return fmt.Errorf("insert mock exam: %w", err)
		}
		if err := spendPoints(ctx, q, profileID, row.ID, cost); err != nil {
			return err
		}
		offset := 0
		for i, s := range snap.Subjects {
			ids := make([]uuid.UUID, len(s.Questions))
			for j, sq := range s.Questions {
				ids[j] = sq.ID
			}
			if err := q.InsertMockAttemptSubject(ctx, db.InsertMockAttemptSubjectParams{
				AttemptID: row.ID, ExamSubjectID: s.ExamSubjectID, Position: int32(i + 1), QuestionCount: int32(len(ids)), //nolint:gosec // small
			}); err != nil {
				return fmt.Errorf("insert mock subject: %w", err)
			}
			esID := s.ExamSubjectID
			if err := q.InsertMockAttemptAnswers(ctx, db.InsertMockAttemptAnswersParams{
				AttemptID: row.ID, ExamSubjectID: &esID, PositionOffset: int32(offset), QuestionIds: ids, //nolint:gosec // small
			}); err != nil {
				return fmt.Errorf("insert mock questions: %w", err)
			}
			offset += len(ids)
		}
		// A mock exam's questions are not counted against the day's free practice questions:
		// mock exams have an allowance and a price of their own.
		return nil
	})
	if err != nil {
		// Two copies of the same request raced; the other one started the exam, and may have
		// used the free mock or the points doing it.
		var pgErr *pgconn.PgError
		var se *Error
		unique := errors.As(err, &pgErr) && pgErr.Code == "23505"
		short := errors.As(err, &se) && (se.Code == CodePointsRequired || se.Code == CodeInsufficientPoints)
		if (unique || short) && n.ClientRequestID != nil {
			if existing, lookupErr := m.store.GetAttemptByClientID(ctx, db.GetAttemptByClientIDParams{ProfileID: &profileID, ClientAttemptID: n.ClientRequestID}); lookupErr == nil {
				return m.Get(ctx, c, existing)
			}
		}
		if unique {
			return MockExam{}, errMockOpen
		}
		return MockExam{}, err
	}
	// Nothing is answered yet, so the exam just written is shown without reading it back.
	return mockView(mockRow{snap: snap, GetMockAttemptRow: db.GetMockAttemptRow{
		ID: row.ID, Status: row.Status, StartedAt: row.StartedAt, DeadlineAt: row.DeadlineAt, ServerTime: row.ServerTime,
	}}, nil), nil
}

type mockRow struct {
	db.GetMockAttemptRow
	snap mockSnapshot
}

func openMock(ctx context.Context, q db.Querier, profileID, id uuid.UUID, lock bool) (mockRow, error) {
	var (
		r   db.GetMockAttemptRow
		err error
	)
	if lock {
		var l db.LockMockAttemptRow
		l, err = q.LockMockAttempt(ctx, id)
		r = db.GetMockAttemptRow(l)
	} else {
		r, err = q.GetMockAttempt(ctx, id)
	}
	if store.NotFound(err) {
		return mockRow{}, errMockNotFound
	}
	if err != nil {
		return mockRow{}, fmt.Errorf("get mock exam: %w", err)
	}
	if r.Kind != "mock" || r.ProfileID == nil || *r.ProfileID != profileID || r.DeadlineAt == nil {
		return mockRow{}, errMockNotFound
	}
	row := mockRow{GetMockAttemptRow: r}
	if err := json.Unmarshal(r.Snapshot, &row.snap); err != nil {
		return mockRow{}, fmt.Errorf("decode snapshot of mock %s: %w", id, err)
	}
	return row, nil
}

func (r mockRow) overdue() bool { return mockOverdue(r.Status, *r.DeadlineAt, r.ServerTime) }

func mockOverdue(status string, deadline, now time.Time) bool {
	return status == "in_progress" && now.After(deadline.Add(mockGrace))
}

// finalize scores an open exam in Go, from the keys in its snapshot, and closes it. The
// caller holds the row lock.
func finalize(ctx context.Context, q db.Querier, r mockRow, status string, at time.Time) error {
	answers, err := q.ListMockAnswers(ctx, r.ID)
	if err != nil {
		return fmt.Errorf("list answers: %w", err)
	}
	chosen := make(map[uuid.UUID]uuid.UUID, len(answers))
	for _, a := range answers {
		if a.SelectedOptionID != nil {
			chosen[a.QuestionID] = *a.SelectedOptionID
		}
	}
	var (
		correctIDs    = []uuid.UUID{}
		totalCorrect  int
		totalScore    float64
		totalMax      float64
		answeredCount int32
		learned       []marked
	)
	for _, s := range r.snap.Subjects {
		correct := 0
		for _, sq := range s.Questions {
			sel, ok := chosen[sq.ID]
			if !ok {
				continue
			}
			answeredCount++
			right := sel == sq.CorrectOptionID
			if right {
				correct++
				correctIDs = append(correctIDs, sq.ID)
			}
			learned = append(learned, marked{sq.TopicID, sq.ID, right})
		}
		score := 0.0
		if len(s.Questions) > 0 {
			score = round2(float64(correct) / float64(len(s.Questions)) * s.MaxScore)
		}
		c := int32(correct) //nolint:gosec // small
		if err := q.SetMockSubjectScore(ctx, db.SetMockSubjectScoreParams{
			AttemptID: r.ID, ExamSubjectID: s.ExamSubjectID, CorrectCount: &c, Score: numeric(score), MaxScore: numeric(s.MaxScore),
		}); err != nil {
			return fmt.Errorf("score subject %s: %w", s.Slug, err)
		}
		totalCorrect += correct
		totalScore += score
		totalMax += s.MaxScore
	}
	if err := learn(ctx, q, *r.ProfileID, learned); err != nil {
		return err
	}
	if err := q.MarkMockAnswers(ctx, db.MarkMockAnswersParams{AttemptID: r.ID, CorrectIds: correctIDs}); err != nil {
		return fmt.Errorf("mark answers: %w", err)
	}
	used := int32(min(at.Sub(r.StartedAt), time.Duration(r.snap.DurationSeconds)*time.Second).Seconds())
	if used < 0 {
		used = 0
	}
	tc := int32(totalCorrect) //nolint:gosec // small
	n, err := q.SubmitMockAttempt(ctx, db.SubmitMockAttemptParams{
		ID: r.ID, Status: status, SubmittedAt: &at, CorrectCount: &tc,
		Score: numeric(totalScore), MaxScore: numeric(totalMax), TimeUsedSeconds: &used,
	})
	if err != nil {
		return fmt.Errorf("submit mock exam: %w", err)
	}
	if n != 1 {
		return fmt.Errorf("submit mock exam %s: %d rows changed", r.ID, n)
	}
	return addUsage(ctx, q, owner{profileID: r.ProfileID}, 0, answeredCount)
}

// settle closes the exam if its time has run out. It reports whether it did.
func settle(ctx context.Context, q db.Querier, r mockRow) (bool, error) {
	if !r.overdue() {
		return false, nil
	}
	return true, finalize(ctx, q, r, "auto_submitted", *r.DeadlineAt)
}

// mockView is the only place a mock snapshot becomes something a client may see. Keys and
// explanations are copied out only when the exam is no longer in progress.
func mockView(r mockRow, answers []db.ListMockAnswersRow) MockExam {
	scored := r.Status != "in_progress"
	byQ := make(map[uuid.UUID]db.ListMockAnswersRow, len(answers))
	for _, a := range answers {
		byQ[a.QuestionID] = a
	}
	out := MockExam{
		ID: r.ID, Status: r.Status, Mode: r.snap.Mode, ExamCode: r.snap.ExamCode,
		DurationSeconds: r.snap.DurationSeconds, FullDurationSeconds: r.snap.FullDurationSeconds,
		StartedAt: r.StartedAt, DeadlineAt: *r.DeadlineAt, ServerTime: r.ServerTime, SubmittedAt: r.SubmittedAt,
		Passages: r.snap.Passages, Questions: []MockQuestion{}, Topics: []TopicScore{},
		PointsCharged: r.snap.PointsCharged,
	}
	if out.Passages == nil {
		out.Passages = []Passage{}
	}
	if !scored {
		out.RemainingSeconds = max(0, int(math.Ceil(r.DeadlineAt.Sub(r.ServerTime).Seconds())))
	}
	topicIndex := map[uuid.UUID]int{}
	position, full := 0, 0
	for _, s := range r.snap.Subjects {
		sv := MockSubjectView{Slug: s.Slug, Name: s.Name, QuestionCount: len(s.Questions), FullQuestionCount: s.FullQuestionCount,
			FirstPosition: position + 1, MaxScore: s.MaxScore}
		correct := 0
		for _, sq := range s.Questions {
			position++
			mq := MockQuestion{ID: sq.ID, Position: position, SubjectSlug: s.Slug, TopicID: sq.TopicID, TopicName: sq.TopicName,
				Stem: sq.Stem, Lang: sq.Lang, Dir: sq.Dir, PassageID: sq.PassageID, Image: sq.Image, IsSample: sq.IsSample, Options: sq.Options}
			a := byQ[sq.ID]
			mq.SelectedOptionID, mq.Version = a.SelectedOptionID, int(a.Version)
			if a.SelectedOptionID != nil {
				sv.AnsweredCount++
			}
			if scored {
				right := a.SelectedOptionID != nil && *a.SelectedOptionID == sq.CorrectOptionID
				mq.Key = &MockKey{CorrectOptionID: sq.CorrectOptionID, IsCorrect: right, Explanation: sq.Explanation}
				ti, ok := topicIndex[sq.TopicID]
				if !ok {
					ti = len(out.Topics)
					topicIndex[sq.TopicID] = ti
					out.Topics = append(out.Topics, TopicScore{TopicID: sq.TopicID, Name: sq.TopicName})
				}
				out.Topics[ti].Total++
				if a.SelectedOptionID != nil {
					out.Topics[ti].Answered++
				}
				if right {
					out.Topics[ti].Correct++
					correct++
				}
			}
			out.Questions = append(out.Questions, mq)
		}
		if scored {
			score := 0.0
			if len(s.Questions) > 0 {
				score = round2(float64(correct) / float64(len(s.Questions)) * s.MaxScore)
			}
			sv.CorrectCount, sv.Score = &correct, &score
		}
		out.AnsweredCount += sv.AnsweredCount
		out.MaxScore += s.MaxScore
		full += s.FullQuestionCount
		out.Subjects = append(out.Subjects, sv)
	}
	out.QuestionCount = position
	out.Shortened = position < full
	if scored {
		if r.CorrectCount != nil {
			c := int(*r.CorrectCount)
			out.CorrectCount = &c
		}
		out.Score = floatPtr(r.Score)
		if r.TimeUsedSeconds != nil {
			u := int(*r.TimeUsedSeconds)
			out.TimeUsedSeconds = &u
		}
	}
	return out
}

func loadMock(ctx context.Context, q db.Querier, profileID, id uuid.UUID) (MockExam, error) {
	r, err := openMock(ctx, q, profileID, id, false)
	if err != nil {
		return MockExam{}, err
	}
	if r.Status != "in_progress" {
		// A finished exam comes with its answers, and may share questions with a running one.
		if err := refuseDuringMock(ctx, q, &profileID, r.ServerTime); err != nil {
			return MockExam{}, err
		}
	}
	answers, err := q.ListMockAnswers(ctx, id)
	if err != nil {
		return MockExam{}, fmt.Errorf("list answers: %w", err)
	}
	return mockView(r, answers), nil
}

// Get returns a mock exam to its owner. Reading an exam whose time has run out submits it.
func (m *Mock) Get(ctx context.Context, c Caller, id uuid.UUID) (MockExam, error) {
	profileID, err := m.student(ctx, c)
	if err != nil {
		return MockExam{}, err
	}
	r, err := openMock(ctx, m.store, profileID, id, false)
	if err != nil {
		return MockExam{}, err
	}
	if r.overdue() {
		if err := m.store.InTx(ctx, func(q db.Querier) error {
			locked, err := openMock(ctx, q, profileID, id, true)
			if err != nil {
				return err
			}
			_, err = settle(ctx, q, locked)
			return err
		}); err != nil {
			return MockExam{}, err
		}
	}
	return loadMock(ctx, m.store, profileID, id)
}

// Save stores answers while the clock is running. An answer can be changed or cleared until
// the exam is submitted; a save that arrives after time is up submits the exam instead.
func (m *Mock) Save(ctx context.Context, c Caller, id uuid.UUID, answers []MockAnswer) (MockSaveResult, error) {
	profileID, err := m.student(ctx, c)
	if err != nil {
		return MockSaveResult{}, err
	}
	if len(answers) == 0 || len(answers) > MaxMockAnswersPerSave {
		return MockSaveResult{}, Invalid(FieldError{Field: "answers", Message: fmt.Sprintf("Send between 1 and %d answers.", MaxMockAnswersPerSave)})
	}
	var (
		out     MockSaveResult
		timeUp  bool
		already bool
	)
	err = m.store.InTx(ctx, func(q db.Querier) error {
		r, err := q.LockMockForSave(ctx, id)
		if store.NotFound(err) {
			return errMockNotFound
		}
		if err != nil {
			return fmt.Errorf("lock mock exam: %w", err)
		}
		if r.Kind != "mock" || r.ProfileID == nil || *r.ProfileID != profileID || r.DeadlineAt == nil {
			return errMockNotFound
		}
		if r.Status != "in_progress" {
			already = true
			return nil
		}
		if mockOverdue(r.Status, *r.DeadlineAt, r.ServerTime) {
			whole, err := openMock(ctx, q, profileID, id, true)
			if err != nil {
				return err
			}
			timeUp, err = settle(ctx, q, whole)
			return err
		}
		batch := latestPerQuestion(answers)
		found, err := q.CheckMockAnswers(ctx, db.CheckMockAnswersParams{AttemptID: id, QuestionIds: batch.questions, OptionIds: batch.options})
		if err != nil {
			return fmt.Errorf("check answers: %w", err)
		}
		for i, f := range found {
			if !f.Asked {
				return Invalid(FieldError{Field: fmt.Sprintf("answers[%d].questionId", batch.from[i]), Message: "That question is not part of this exam."})
			}
			if !f.Offered {
				return Invalid(FieldError{Field: fmt.Sprintf("answers[%d].optionId", batch.from[i]), Message: "That is not one of this question's options."})
			}
		}
		if err := q.SaveMockAnswers(ctx, db.SaveMockAnswersParams{
			AttemptID: id, QuestionIds: batch.questions, OptionIds: batch.options, Versions: batch.versions, TimesSpentMs: batch.times,
		}); err != nil {
			return fmt.Errorf("save answers: %w", err)
		}
		answered, err := q.CountMockAnswers(ctx, id)
		if err != nil {
			return fmt.Errorf("count answers: %w", err)
		}
		out.AnsweredCount = int(answered)
		out.ServerTime = r.ServerTime
		out.RemainingSeconds = max(0, int(math.Ceil(r.DeadlineAt.Sub(r.ServerTime).Seconds())))
		return nil
	})
	switch {
	case err != nil:
		return MockSaveResult{}, err
	case timeUp:
		return MockSaveResult{}, errMockOver
	case already:
		return MockSaveResult{}, errMockDone
	}
	return out, nil
}

// answerBatch is a save laid out as the columns the database takes. from holds each answer's
// place in the request, for error messages.
type answerBatch struct {
	questions, options []uuid.UUID
	versions, times    []int32
	from               []int
}

// latestPerQuestion keeps the newest answer where one save carries a question more than once.
func latestPerQuestion(answers []MockAnswer) answerBatch {
	newest := make(map[uuid.UUID]int, len(answers))
	for i, a := range answers {
		if j, ok := newest[a.QuestionID]; !ok || a.Version > answers[j].Version {
			newest[a.QuestionID] = i
		}
	}
	var b answerBatch
	for i, a := range answers {
		if newest[a.QuestionID] != i {
			continue
		}
		option := uuid.Nil
		if a.OptionID != nil {
			option = *a.OptionID
		}
		b.questions = append(b.questions, a.QuestionID)
		b.options = append(b.options, option)
		b.versions = append(b.versions, int32(a.Version)) //nolint:gosec // bounded by the request schema
		b.times = append(b.times, int32(a.TimeSpentMs))   //nolint:gosec // bounded by the request schema
		b.from = append(b.from, i)
	}
	return b
}

// Submit scores the exam and returns the result. Submitting again returns the same result.
func (m *Mock) Submit(ctx context.Context, c Caller, id uuid.UUID) (MockExam, error) {
	profileID, err := m.student(ctx, c)
	if err != nil {
		return MockExam{}, err
	}
	var result *MockExam
	err = m.store.InTx(ctx, func(q db.Querier) error {
		r, err := openMock(ctx, q, profileID, id, true)
		if err != nil {
			return err
		}
		if r.Status != "in_progress" {
			return nil
		}
		done, err := settle(ctx, q, r)
		if err != nil {
			return err
		}
		if !done {
			at := r.ServerTime
			if at.After(*r.DeadlineAt) {
				at = *r.DeadlineAt
			}
			if err := finalize(ctx, q, r, "submitted", at); err != nil {
				return err
			}
		}
		// The questions are already in hand; only the outcome is new.
		o, err := q.GetMockOutcome(ctx, id)
		if err != nil {
			return fmt.Errorf("get outcome: %w", err)
		}
		r.Status, r.SubmittedAt, r.CorrectCount, r.Score = o.Status, o.SubmittedAt, o.CorrectCount, o.Score
		r.MaxScore, r.TimeUsedSeconds, r.ServerTime = o.MaxScore, o.TimeUsedSeconds, o.ServerTime
		answers, err := q.ListMockAnswers(ctx, id)
		if err != nil {
			return fmt.Errorf("list answers: %w", err)
		}
		v := mockView(r, answers)
		result = &v
		return nil
	})
	if err != nil {
		return MockExam{}, err
	}
	if result != nil {
		return *result, nil
	}
	return loadMock(ctx, m.store, profileID, id)
}

// List returns one page of the student's mock exams, newest first, and the next cursor.
func (m *Mock) List(ctx context.Context, c Caller, limit int, cursor string) ([]MockExamSummary, string, error) {
	profileID, err := m.student(ctx, c)
	if err != nil {
		return nil, "", err
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}
	// Close an exam that ran out of time unseen, so the list never shows it as running.
	if open, err := m.store.GetOpenMockForProfile(ctx, &profileID); err == nil {
		if _, err := m.Get(ctx, c, open.ID); err != nil {
			return nil, "", err
		}
	} else if !store.NotFound(err) {
		return nil, "", fmt.Errorf("look up open mock: %w", err)
	}
	arg := db.ListMockExamsParams{ProfileID: &profileID, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", Invalid(FieldError{Field: "cursor", Message: "That cursor is not valid."})
		}
		arg.BeforeStartedAt, arg.BeforeID = &at, &id
	}
	rows, err := m.store.ListMockExams(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list mock exams: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.StartedAt, last.ID)
	}
	out := make([]MockExamSummary, 0, len(rows))
	for _, r := range rows {
		s := MockExamSummary{ID: r.ID, Status: r.Status, Mode: r.Mode, ExamCode: r.ExamCode, SubjectNames: r.SubjectNames,
			QuestionCount: int(r.QuestionCount), StartedAt: r.StartedAt, SubmittedAt: r.SubmittedAt,
			Score: floatPtr(r.Score), MaxScore: floatPtr(r.MaxScore)}
		if r.DeadlineAt != nil {
			s.DeadlineAt = *r.DeadlineAt
		}
		if r.CorrectCount != nil {
			c := int(*r.CorrectCount)
			s.CorrectCount = &c
		}
		out = append(out, s)
	}
	return out, next, nil
}

// SubmitOverdue closes every exam whose time ran out without the student coming back. The
// worker calls it on a schedule. It returns how many it closed.
func SubmitOverdue(ctx context.Context, s PracticeStore, limit int) (int, error) {
	ids, err := s.ListOverdueMockIDs(ctx, db.ListOverdueMockIDsParams{GraceSeconds: int32(mockGrace.Seconds()), MaxRows: int32(limit)}) //nolint:gosec // small
	if err != nil {
		return 0, fmt.Errorf("list overdue mock exams: %w", err)
	}
	closed := 0
	for _, id := range ids {
		err := s.InTx(ctx, func(q db.Querier) error {
			l, err := q.LockMockAttempt(ctx, id)
			if err != nil {
				return fmt.Errorf("lock mock exam: %w", err)
			}
			r := mockRow{GetMockAttemptRow: db.GetMockAttemptRow(l)}
			if r.ProfileID == nil || r.DeadlineAt == nil {
				return nil
			}
			if err := json.Unmarshal(r.Snapshot, &r.snap); err != nil {
				return fmt.Errorf("decode snapshot of mock %s: %w", id, err)
			}
			done, err := settle(ctx, q, r)
			if done && err == nil {
				closed++
			}
			return err
		})
		if err != nil {
			return closed, err
		}
	}
	return closed, nil
}
