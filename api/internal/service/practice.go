package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Limits on practice sets.
const (
	MaxPracticeQuestions = 50
	// GuestPracticeQuestions is the size of the one free set a visitor gets without an account.
	GuestPracticeQuestions = 10
	guestSessionLifetime   = 24 * time.Hour
	// openPracticeSetsKept is how many unfinished sets a student can hold; older ones are closed.
	openPracticeSetsKept = 5
)

// Practice set sources.
const (
	SourceBank      = "bank"
	SourceMissed    = "missed"
	SourceBookmarks = "bookmarks"
)

// Caller is whoever is making a practice request: a signed-in student or a guest holding a
// trial token. Exactly one of the two is set.
type Caller struct {
	Identity   *auth.Identity
	GuestToken string
}

// owner is a resolved Caller: the database row that owns an attempt.
type owner struct {
	profileID *uuid.UUID
	guestID   *uuid.UUID
}

func (o owner) owns(profileID, guestID *uuid.UUID) bool {
	switch {
	case o.profileID != nil:
		return profileID != nil && *profileID == *o.profileID
	case o.guestID != nil:
		return guestID != nil && *guestID == *o.guestID
	}
	return false
}

// The snapshot is the set as it was when it was built, answer keys included. It is stored
// with the attempt and never sent to a client; view() decides what leaves the service.
type snapshot struct {
	Version       int            `json:"v"`
	ExamCode      string         `json:"examCode"`
	SubjectSlug   string         `json:"subjectSlug"`
	SubjectName   string         `json:"subjectName"`
	ExamSubjectID uuid.UUID      `json:"examSubjectId"`
	Source        string         `json:"source"`
	Passages      []Passage      `json:"passages"`
	Questions     []snapQuestion `json:"questions"`
	// ShortenedByLimit records that the day's free questions ran out before the set was full
	// and the student had not said to spend points. PointsCharged is what the set cost.
	ShortenedByLimit bool  `json:"shortenedByLimit,omitempty"`
	PointsCharged    int64 `json:"pointsCharged,omitempty"`
}

// trimmed returns the snapshot cut down to its first n questions, with only the passages
// those questions use.
func (s snapshot) trimmed(n int) snapshot {
	if n >= len(s.Questions) {
		return s
	}
	s.Questions = s.Questions[:n]
	used := map[uuid.UUID]bool{}
	for _, q := range s.Questions {
		if q.PassageID != nil {
			used[*q.PassageID] = true
		}
	}
	passages := []Passage{}
	for _, p := range s.Passages {
		if used[p.ID] {
			passages = append(passages, p)
		}
	}
	s.Passages = passages
	s.ShortenedByLimit = true
	return s
}

type snapQuestion struct {
	ID              uuid.UUID        `json:"id"`
	TopicID         uuid.UUID        `json:"topicId"`
	TopicName       string           `json:"topicName"`
	Stem            string           `json:"stem"`
	Lang            string           `json:"lang"`
	Dir             string           `json:"dir"`
	PassageID       *uuid.UUID       `json:"passageId,omitempty"`
	Image           *QuestionImage   `json:"image,omitempty"`
	Year            *int             `json:"year,omitempty"`
	IsSample        bool             `json:"isSample"`
	Options         []PracticeOption `json:"options"`
	CorrectOptionID uuid.UUID        `json:"correctOptionId"`
	Explanation     string           `json:"explanation"`
}

// Passage is text shared by several questions.
type Passage struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	Body  string    `json:"body"`
	Lang  string    `json:"lang"`
	Dir   string    `json:"dir"`
}

// QuestionImage points at a media asset.
type QuestionImage struct {
	MediaID uuid.UUID `json:"mediaId"`
	Alt     string    `json:"alt"`
	Width   *int      `json:"width,omitempty"`
	Height  *int      `json:"height,omitempty"`
}

// PracticeOption is an answer option as a student sees it. It has no field that could say
// whether it is correct.
type PracticeOption struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
	Body  string    `json:"body"`
	Lang  *string   `json:"lang,omitempty"`
	Dir   *string   `json:"dir,omitempty"`
}

// QuestionResult is what a student learns after answering.
type QuestionResult struct {
	SelectedOptionID uuid.UUID
	IsCorrect        bool
	CorrectOptionID  uuid.UUID
	Explanation      string
}

// PracticeQuestion is a question as sent to a student. Result is nil until it is answered.
type PracticeQuestion struct {
	ID         uuid.UUID
	Position   int
	TopicID    uuid.UUID
	TopicName  string
	Stem       string
	Lang, Dir  string
	PassageID  *uuid.UUID
	Image      *QuestionImage
	Year       *int
	IsSample   bool
	Bookmarked bool
	Options    []PracticeOption
	Result     *QuestionResult
}

// TopicScore is the score in one topic of a set.
type TopicScore struct {
	TopicID                  uuid.UUID
	Name                     string
	Total, Answered, Correct int
}

// PracticeSet is a set as sent to its owner.
type PracticeSet struct {
	ID                                         uuid.UUID
	Status                                     string
	ExamCode, SubjectSlug, SubjectName         string
	QuestionCount, AnsweredCount, CorrectCount int
	StartedAt                                  time.Time
	FinishedAt                                 *time.Time
	Questions                                  []PracticeQuestion
	Passages                                   []Passage
	Topics                                     []TopicScore
	// ShortenedByLimit is true when the day's free questions ran out before the set was full.
	// PointsCharged is what the set cost its owner.
	ShortenedByLimit bool
	PointsCharged    int64
}

// PracticeSetSummary is one row of the student's list of sets.
type PracticeSetSummary struct {
	ID                                         uuid.UUID
	Status                                     string
	ExamCode, SubjectSlug, SubjectName         string
	QuestionCount, AnsweredCount, CorrectCount int
	StartedAt                                  time.Time
	FinishedAt                                 *time.Time
}

// NewPracticeSet is a request to build a set.
type NewPracticeSet struct {
	ExamCode, SubjectSlug string
	TopicIDs              []uuid.UUID
	Year                  *int
	Count                 int
	Source                string
	ClientRequestID       *uuid.UUID
	// UsePoints says the student agreed to pay for questions beyond the day's free ones.
	UsePoints bool
	// MaxPoints is the most they agreed to, or nil for no limit of their own.
	MaxPoints *int64
}

// AnswerResult is the reply to one answer.
type AnswerResult struct {
	QuestionID                                 uuid.UUID
	Result                                     QuestionResult
	AnsweredCount, CorrectCount, QuestionCount int
}

// GuestSession is a new guest trial. Token is the only copy of the secret.
type GuestSession struct {
	Token     string
	ExpiresAt time.Time
}

// PracticeStore is the data the practice service needs.
type PracticeStore interface {
	db.Querier
	InTx(ctx context.Context, fn func(q db.Querier) error) error
}

// ProfileResolver turns a verified identity into a profile, creating it if needed and
// refusing suspended accounts.
type ProfileResolver interface {
	Current(ctx context.Context, who auth.Identity) (Profile, error)
}

// Practice runs practice sets, the missed-questions bank and bookmarks.
type Practice struct {
	store    PracticeStore
	profiles ProfileResolver
	now      func() time.Time
}

// NewPractice builds the service.
func NewPractice(s PracticeStore, p ProfileResolver) *Practice {
	return &Practice{store: s, profiles: p, now: time.Now}
}

var (
	errGuestExpired  = &Error{Code: CodeUnauthenticated, Message: "Your free trial has ended. Create a free account to keep practising."}
	errGuestUsed     = &Error{Code: CodeForbidden, Message: "You have used your free practice set. Create a free account to keep practising."}
	errSetNotFound   = NotFound("That practice set")
	errSetFinished   = &Error{Code: CodeConflict, Message: "This practice set is finished."}
	errStudentsOnly  = &Error{Code: CodeForbidden, Message: "Create a free account to use this."}
	errNoQuestionsFn = func(field, msg string) *Error { return Invalid(FieldError{Field: field, Message: msg}) }
)

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// StartGuestSession issues a trial token. Only its hash is stored.
func (p *Practice) StartGuestSession(ctx context.Context) (GuestSession, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return GuestSession{}, fmt.Errorf("generate guest token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	expires := p.now().Add(guestSessionLifetime).UTC()
	if _, err := p.store.CreateGuestSession(ctx, db.CreateGuestSessionParams{TokenHash: hashToken(token), ExpiresAt: expires}); err != nil {
		return GuestSession{}, fmt.Errorf("create guest session: %w", err)
	}
	return GuestSession{Token: token, ExpiresAt: expires}, nil
}

func (p *Practice) resolve(ctx context.Context, c Caller) (owner, error) {
	if c.Identity != nil {
		prof, err := p.profiles.Current(ctx, *c.Identity)
		if err != nil {
			return owner{}, err
		}
		return owner{profileID: &prof.ID}, nil
	}
	if c.GuestToken == "" {
		return owner{}, &Error{Code: CodeUnauthenticated, Message: "Sign in to continue."}
	}
	g, err := p.store.GetGuestSessionByTokenHash(ctx, hashToken(c.GuestToken))
	if store.NotFound(err) {
		return owner{}, errGuestExpired
	}
	if err != nil {
		return owner{}, fmt.Errorf("get guest session: %w", err)
	}
	if g.ClaimedBy != nil || !g.ExpiresAt.After(p.now()) {
		return owner{}, errGuestExpired
	}
	return owner{guestID: &g.ID}, nil
}

func (p *Practice) student(ctx context.Context, c Caller) (uuid.UUID, error) {
	if c.Identity == nil {
		return uuid.Nil, errStudentsOnly
	}
	o, err := p.resolve(ctx, c)
	if err != nil {
		return uuid.Nil, err
	}
	return *o.profileID, nil
}

type subjectRef struct {
	examID, examSubjectID, subjectID uuid.UUID
	examCode, slug, name             string
}

func (p *Practice) subject(ctx context.Context, examCode, slug string) (subjectRef, error) {
	e, err := p.store.GetActiveExamByCode(ctx, examCode)
	if store.NotFound(err) {
		return subjectRef{}, errNoQuestionsFn("examCode", "That exam does not exist.")
	}
	if err != nil {
		return subjectRef{}, fmt.Errorf("get exam %q: %w", examCode, err)
	}
	s, err := p.store.GetExamSubjectBySlug(ctx, db.GetExamSubjectBySlugParams{ExamID: e.ID, Slug: slug})
	if store.NotFound(err) {
		return subjectRef{}, errNoQuestionsFn("subjectSlug", "That subject is not offered in this exam.")
	}
	if err != nil {
		return subjectRef{}, fmt.Errorf("get subject %q: %w", slug, err)
	}
	return subjectRef{examID: e.ID, examSubjectID: s.ID, subjectID: s.SubjectID, examCode: e.Code, slug: s.Slug, name: s.Name}, nil
}

// Create builds a set and fixes its questions.
func (p *Practice) Create(ctx context.Context, c Caller, n NewPracticeSet) (PracticeSet, error) {
	o, err := p.resolve(ctx, c)
	if err != nil {
		return PracticeSet{}, err
	}
	if err := refuseDuringMock(ctx, p.store, o.profileID, p.now()); err != nil {
		return PracticeSet{}, err
	}
	if n.Source == "" {
		n.Source = SourceBank
	}
	if n.Count < 1 || n.Count > MaxPracticeQuestions {
		return PracticeSet{}, errNoQuestionsFn("count", fmt.Sprintf("Choose between 1 and %d questions.", MaxPracticeQuestions))
	}
	if o.guestID != nil {
		if n.Source != SourceBank {
			return PracticeSet{}, errStudentsOnly
		}
		if n.Count > GuestPracticeQuestions {
			n.Count = GuestPracticeQuestions
		}
		n.ClientRequestID = nil
	}
	if o.profileID != nil && n.ClientRequestID != nil {
		if id, err := p.store.GetAttemptByClientID(ctx, db.GetAttemptByClientIDParams{ProfileID: o.profileID, ClientAttemptID: n.ClientRequestID}); err == nil {
			return p.load(ctx, p.store, o, id)
		} else if !store.NotFound(err) {
			return PracticeSet{}, fmt.Errorf("look up repeated request: %w", err)
		}
	}
	id, err := p.create(ctx, o, n, "online", nil)
	if err != nil {
		return PracticeSet{}, err
	}
	return p.load(ctx, p.store, o, id)
}

// create builds a set and returns its attempt. The request has been checked and is not known
// to be a repeat. also, if given, runs in the same transaction once the set exists.
func (p *Practice) create(ctx context.Context, o owner, n NewPracticeSet, origin string, also func(q db.Querier, id uuid.UUID, ref subjectRef, snap snapshot) error) (uuid.UUID, error) {
	ref, err := p.subject(ctx, n.ExamCode, n.SubjectSlug)
	if err != nil {
		return uuid.Nil, err
	}

	ids, err := p.pick(ctx, o, ref, n)
	if err != nil {
		return uuid.Nil, err
	}
	snap, err := p.buildSnapshot(ctx, ref, n.Source, ids)
	if err != nil {
		return uuid.Nil, err
	}
	var year *int32
	if n.Year != nil {
		y := int32(*n.Year) //nolint:gosec // bounded by the request schema
		year = &y
	}

	var id uuid.UUID
	err = p.store.InTx(ctx, func(q db.Querier) error {
		if o.guestID != nil {
			// Locking the session row makes "one set per guest" hold under concurrent requests.
			if _, err := q.LockGuestSessionByID(ctx, *o.guestID); err != nil {
				return fmt.Errorf("lock guest session: %w", err)
			}
			used, err := q.CountAttemptsForGuest(ctx, o.guestID)
			if err != nil {
				return fmt.Errorf("count guest sets: %w", err)
			}
			if used > 0 {
				return errGuestUsed
			}
		}
		var cost int64
		if o.profileID != nil {
			// The free questions and the price of going past them are applied here, under a
			// lock on today's count, so the questions served, the count of them and any
			// charge are saved together or not at all.
			serve, charge, err := reserveQuestions(ctx, q, *o.profileID, len(snap.Questions), n.UsePoints, n.MaxPoints)
			if err != nil {
				return err
			}
			snap = snap.trimmed(serve)
			cost, snap.PointsCharged = charge, charge
		}
		raw, err := json.Marshal(snap)
		if err != nil {
			return fmt.Errorf("encode snapshot: %w", err)
		}
		ordered := make([]uuid.UUID, len(snap.Questions))
		for i, sq := range snap.Questions {
			ordered[i] = sq.ID
		}
		count := int32(len(ordered)) //nolint:gosec // at most MaxDownloadQuestions
		row, err := q.InsertPracticeAttempt(ctx, db.InsertPracticeAttemptParams{
			ProfileID: o.profileID, GuestSessionID: o.guestID, ExamID: ref.examID, Year: year,
			Snapshot: raw, QuestionCount: count, ClientAttemptID: n.ClientRequestID, Origin: origin,
		})
		if err != nil {
			return fmt.Errorf("insert practice set: %w", err)
		}
		id = row.ID
		if o.profileID != nil {
			if err := spendPoints(ctx, q, *o.profileID, id, cost); err != nil {
				return err
			}
		}
		if err := q.InsertAttemptSubject(ctx, db.InsertAttemptSubjectParams{AttemptID: id, ExamSubjectID: ref.examSubjectID, QuestionCount: count}); err != nil {
			return fmt.Errorf("insert set subject: %w", err)
		}
		if err := q.InsertAttemptAnswers(ctx, db.InsertAttemptAnswersParams{AttemptID: id, ExamSubjectID: &ref.examSubjectID, QuestionIds: ordered}); err != nil {
			return fmt.Errorf("insert set questions: %w", err)
		}
		if err := addUsage(ctx, q, o, count, 0); err != nil {
			return err
		}
		if o.profileID != nil {
			if err := q.AbandonSurplusPracticeSets(ctx, db.AbandonSurplusPracticeSetsParams{ProfileID: o.profileID, Keep: openPracticeSetsKept}); err != nil {
				return fmt.Errorf("close old sets: %w", err)
			}
		}
		if also != nil {
			return also(q, id, ref, snap)
		}
		return nil
	})
	if err != nil {
		// Two copies of the same request raced; the other one created the set, and may have
		// taken the last of today's free questions, or of the points, doing it.
		var pgErr *pgconn.PgError
		var se *Error
		raced := errors.As(err, &pgErr) && pgErr.Code == "23505" || errors.As(err, &se) && (se.Code == CodeDailyLimit || se.Code == CodeInsufficientPoints)
		if raced && o.profileID != nil && n.ClientRequestID != nil {
			existing, lookupErr := p.store.GetAttemptByClientID(ctx, db.GetAttemptByClientIDParams{ProfileID: o.profileID, ClientAttemptID: n.ClientRequestID})
			if lookupErr == nil {
				return existing, nil
			}
		}
		return uuid.Nil, err
	}
	return id, nil
}

func addUsage(ctx context.Context, q db.Querier, o owner, served, answered int32) error {
	var err error
	if o.profileID != nil {
		err = q.AddDailyUsageForProfile(ctx, db.AddDailyUsageForProfileParams{ProfileID: o.profileID, QuestionsServed: served, QuestionsAnswered: answered})
	} else {
		err = q.AddDailyUsageForGuest(ctx, db.AddDailyUsageForGuestParams{GuestSessionID: o.guestID, QuestionsServed: served, QuestionsAnswered: answered})
	}
	if err != nil {
		return fmt.Errorf("record usage: %w", err)
	}
	return nil
}

func (p *Practice) pick(ctx context.Context, o owner, ref subjectRef, n NewPracticeSet) ([]uuid.UUID, error) {
	limit := int32(n.Count) //nolint:gosec // validated above
	var (
		ids []uuid.UUID
		err error
	)
	switch n.Source {
	case SourceBank:
		var year *int32
		if n.Year != nil {
			y := int32(*n.Year) //nolint:gosec // bounded by the request schema
			year = &y
		}
		topics := n.TopicIDs
		if topics == nil {
			topics = []uuid.UUID{}
		}
		ids, err = p.store.PickBankQuestionIDs(ctx, db.PickBankQuestionIDsParams{
			SubjectID: ref.subjectID, ExamID: &ref.examID, TopicIds: topics, Year: year, ProfileID: o.profileID, MaxRows: limit,
		})
		if err == nil && len(ids) == 0 {
			return nil, errNoQuestionsFn("topicIds", "There are no questions for that choice yet. Try other topics or remove the year.")
		}
	case SourceMissed:
		ids, err = p.store.PickMissedQuestionIDs(ctx, db.PickMissedQuestionIDsParams{ProfileID: *o.profileID, SubjectID: ref.subjectID, MaxRows: limit})
		if err == nil && len(ids) == 0 {
			return nil, errNoQuestionsFn("source", "You have no missed questions in this subject.")
		}
	case SourceBookmarks:
		ids, err = p.store.PickBookmarkedQuestionIDs(ctx, db.PickBookmarkedQuestionIDsParams{ProfileID: *o.profileID, SubjectID: ref.subjectID, MaxRows: limit})
		if err == nil && len(ids) == 0 {
			return nil, errNoQuestionsFn("source", "You have no saved questions in this subject.")
		}
	default:
		return nil, errNoQuestionsFn("source", "Unknown question source.")
	}
	if err != nil {
		return nil, fmt.Errorf("pick %s questions: %w", n.Source, err)
	}
	return ids, nil
}

func (p *Practice) buildSnapshot(ctx context.Context, ref subjectRef, source string, ids []uuid.UUID) (snapshot, error) {
	snap := snapshot{Version: 1, ExamCode: ref.examCode, SubjectSlug: ref.slug, SubjectName: ref.name,
		ExamSubjectID: ref.examSubjectID, Source: source, Passages: []Passage{}}
	rows, err := p.store.GetQuestionsWithKeys(ctx, ids)
	if err != nil {
		return snap, fmt.Errorf("load questions: %w", err)
	}
	opts, err := p.store.GetOptionsWithKeys(ctx, ids)
	if err != nil {
		return snap, fmt.Errorf("load options: %w", err)
	}
	byID := make(map[uuid.UUID]*snapQuestion, len(rows))
	for _, r := range rows {
		if r.TopicID == nil {
			continue // unpublishable; the schema already prevents this for published questions
		}
		q := &snapQuestion{ID: r.ID, TopicID: *r.TopicID, TopicName: r.TopicName, Stem: r.Stem, Lang: r.Lang, Dir: r.Dir,
			PassageID: r.PassageID, IsSample: r.IsSample, Explanation: r.Explanation}
		if r.Year != nil {
			y := int(*r.Year)
			q.Year = &y
		}
		if r.MediaID != nil {
			img := &QuestionImage{MediaID: *r.MediaID}
			if r.MediaAlt != nil {
				img.Alt = *r.MediaAlt
			}
			if r.MediaWidth != nil && r.MediaHeight != nil {
				w, h := int(*r.MediaWidth), int(*r.MediaHeight)
				img.Width, img.Height = &w, &h
			}
			q.Image = img
		}
		byID[r.ID] = q
	}
	for _, o := range opts {
		q, ok := byID[o.QuestionID]
		if !ok {
			continue
		}
		q.Options = append(q.Options, PracticeOption{ID: o.ID, Label: o.Label, Body: o.Body, Lang: o.Lang, Dir: o.Dir})
		if o.IsCorrect {
			q.CorrectOptionID = o.ID
		}
	}

	// Keep the picked order, but bring questions that share a passage together, so the
	// student reads the passage once.
	placed := map[uuid.UUID]bool{}
	passageIDs := []uuid.UUID{}
	for _, id := range ids {
		q, ok := byID[id]
		if !ok || placed[id] || q.CorrectOptionID == uuid.Nil || len(q.Options) < 2 {
			continue
		}
		snap.Questions = append(snap.Questions, *q)
		placed[id] = true
		if q.PassageID == nil {
			continue
		}
		passageIDs = append(passageIDs, *q.PassageID)
		for _, other := range ids {
			oq, ok := byID[other]
			if ok && !placed[other] && oq.PassageID != nil && *oq.PassageID == *q.PassageID && oq.CorrectOptionID != uuid.Nil {
				snap.Questions = append(snap.Questions, *oq)
				placed[other] = true
			}
		}
	}
	if len(snap.Questions) == 0 {
		return snap, errNoQuestionsFn("topicIds", "There are no questions for that choice yet.")
	}
	if len(passageIDs) > 0 {
		prows, err := p.store.GetPassagesByIDs(ctx, passageIDs)
		if err != nil {
			return snap, fmt.Errorf("load passages: %w", err)
		}
		for _, r := range prows {
			snap.Passages = append(snap.Passages, Passage{ID: r.ID, Title: r.Title, Body: r.Body, Lang: r.Lang, Dir: r.Dir})
		}
	}
	return snap, nil
}

type attemptRow struct {
	ID             uuid.UUID
	ProfileID      *uuid.UUID
	GuestSessionID *uuid.UUID
	Kind           string
	Snapshot       json.RawMessage
	StartedAt      time.Time
	SubmittedAt    *time.Time
	Status         string
}

// open fetches a practice attempt and checks the caller owns it. Someone else's set and a
// set that does not exist are indistinguishable to the caller.
func open(ctx context.Context, q db.Querier, o owner, id uuid.UUID, lock bool) (attemptRow, snapshot, error) {
	var a attemptRow
	var err error
	if lock {
		var r db.LockAttemptRow
		r, err = q.LockAttempt(ctx, id)
		a = attemptRow{r.ID, r.ProfileID, r.GuestSessionID, r.Kind, r.Snapshot, r.StartedAt, r.SubmittedAt, r.Status}
	} else {
		var r db.GetAttemptRow
		r, err = q.GetAttempt(ctx, id)
		a = attemptRow{r.ID, r.ProfileID, r.GuestSessionID, r.Kind, r.Snapshot, r.StartedAt, r.SubmittedAt, r.Status}
	}
	if store.NotFound(err) {
		return a, snapshot{}, errSetNotFound
	}
	if err != nil {
		return a, snapshot{}, fmt.Errorf("get practice set: %w", err)
	}
	if a.Kind != "practice" || !o.owns(a.ProfileID, a.GuestSessionID) {
		return a, snapshot{}, errSetNotFound
	}
	var snap snapshot
	if err := json.Unmarshal(a.Snapshot, &snap); err != nil {
		return a, snapshot{}, fmt.Errorf("decode snapshot of set %s: %w", id, err)
	}
	return a, snap, nil
}

// view is the only place a snapshot becomes something a client may see. A question's key
// and explanation are copied out only if that question has been answered.
func view(a attemptRow, snap snapshot, answers []db.ListAttemptAnswersRow, bookmarked map[uuid.UUID]bool) PracticeSet {
	answered := make(map[uuid.UUID]db.ListAttemptAnswersRow, len(answers))
	for _, ans := range answers {
		if ans.AnsweredAt != nil && ans.SelectedOptionID != nil {
			answered[ans.QuestionID] = ans
		}
	}
	set := PracticeSet{
		ID: a.ID, Status: a.Status, ExamCode: snap.ExamCode, SubjectSlug: snap.SubjectSlug, SubjectName: snap.SubjectName,
		QuestionCount: len(snap.Questions), StartedAt: a.StartedAt, FinishedAt: a.SubmittedAt,
		Questions: make([]PracticeQuestion, 0, len(snap.Questions)), Passages: snap.Passages, Topics: []TopicScore{},
		ShortenedByLimit: snap.ShortenedByLimit, PointsCharged: snap.PointsCharged,
	}
	if set.Passages == nil {
		set.Passages = []Passage{}
	}
	topicIndex := map[uuid.UUID]int{}
	for i, sq := range snap.Questions {
		q := PracticeQuestion{
			ID: sq.ID, Position: i + 1, TopicID: sq.TopicID, TopicName: sq.TopicName, Stem: sq.Stem, Lang: sq.Lang, Dir: sq.Dir,
			PassageID: sq.PassageID, Image: sq.Image, Year: sq.Year, IsSample: sq.IsSample, Bookmarked: bookmarked[sq.ID],
			Options: sq.Options,
		}
		ti, ok := topicIndex[sq.TopicID]
		if !ok {
			ti = len(set.Topics)
			topicIndex[sq.TopicID] = ti
			set.Topics = append(set.Topics, TopicScore{TopicID: sq.TopicID, Name: sq.TopicName})
		}
		set.Topics[ti].Total++
		if ans, ok := answered[sq.ID]; ok {
			correct := *ans.SelectedOptionID == sq.CorrectOptionID
			q.Result = &QuestionResult{SelectedOptionID: *ans.SelectedOptionID, IsCorrect: correct, CorrectOptionID: sq.CorrectOptionID, Explanation: sq.Explanation}
			set.AnsweredCount++
			set.Topics[ti].Answered++
			if correct {
				set.CorrectCount++
				set.Topics[ti].Correct++
			}
		}
		set.Questions = append(set.Questions, q)
	}
	return set
}

func (p *Practice) load(ctx context.Context, q db.Querier, o owner, id uuid.UUID) (PracticeSet, error) {
	a, snap, err := open(ctx, q, o, id, false)
	if err != nil {
		return PracticeSet{}, err
	}
	answers, err := q.ListAttemptAnswers(ctx, id)
	if err != nil {
		return PracticeSet{}, fmt.Errorf("list answers: %w", err)
	}
	bookmarked := map[uuid.UUID]bool{}
	if o.profileID != nil {
		ids := make([]uuid.UUID, len(snap.Questions))
		for i, sq := range snap.Questions {
			ids[i] = sq.ID
		}
		rows, err := q.ListBookmarkedAmong(ctx, db.ListBookmarkedAmongParams{ProfileID: *o.profileID, Ids: ids})
		if err != nil {
			return PracticeSet{}, fmt.Errorf("list bookmarks: %w", err)
		}
		for _, id := range rows {
			bookmarked[id] = true
		}
	}
	return view(a, snap, answers, bookmarked), nil
}

// Get returns a set to its owner.
func (p *Practice) Get(ctx context.Context, c Caller, id uuid.UUID) (PracticeSet, error) {
	o, err := p.resolve(ctx, c)
	if err != nil {
		return PracticeSet{}, err
	}
	if err := refuseDuringMock(ctx, p.store, o.profileID, p.now()); err != nil {
		return PracticeSet{}, err
	}
	return p.load(ctx, p.store, o, id)
}

// Answer marks one answer. The first answer to a question stands; repeating the request
// returns that first result.
func (p *Practice) Answer(ctx context.Context, c Caller, setID, questionID, optionID uuid.UUID, timeSpentMs int) (AnswerResult, error) {
	o, err := p.resolve(ctx, c)
	if err != nil {
		return AnswerResult{}, err
	}
	if err := refuseDuringMock(ctx, p.store, o.profileID, p.now()); err != nil {
		return AnswerResult{}, err
	}
	var out AnswerResult
	err = p.store.InTx(ctx, func(q db.Querier) error {
		a, snap, err := open(ctx, q, o, setID, true)
		if err != nil {
			return err
		}
		var sq *snapQuestion
		for i := range snap.Questions {
			if snap.Questions[i].ID == questionID {
				sq = &snap.Questions[i]
				break
			}
		}
		if sq == nil {
			return Invalid(FieldError{Field: "questionId", Message: "That question is not part of this set."})
		}
		answers, err := q.ListAttemptAnswers(ctx, setID)
		if err != nil {
			return fmt.Errorf("list answers: %w", err)
		}
		already := false
		for _, ans := range answers {
			if ans.QuestionID == questionID && ans.AnsweredAt != nil {
				already = true
			}
		}
		if !already {
			if a.Status != "in_progress" {
				return errSetFinished
			}
			valid := false
			for _, opt := range sq.Options {
				if opt.ID == optionID {
					valid = true
				}
			}
			if !valid {
				return Invalid(FieldError{Field: "optionId", Message: "That is not one of this question's options."})
			}
			correct := optionID == sq.CorrectOptionID
			n, err := q.RecordPracticeAnswer(ctx, db.RecordPracticeAnswerParams{
				AttemptID: setID, QuestionID: questionID, SelectedOptionID: &optionID, IsCorrect: &correct,
				TimeSpentMs: int32(timeSpentMs), //nolint:gosec // bounded by the request schema
			})
			if err != nil {
				return fmt.Errorf("record answer: %w", err)
			}
			if n != 1 {
				return fmt.Errorf("record answer: %d rows changed in set %s", n, setID)
			}
			if err := addUsage(ctx, q, o, 0, 1); err != nil {
				return err
			}
			if o.profileID != nil {
				if err := learn(ctx, q, *o.profileID, []marked{{sq.TopicID, questionID, correct}}); err != nil {
					return err
				}
			}
			if answers, err = q.ListAttemptAnswers(ctx, setID); err != nil {
				return fmt.Errorf("list answers: %w", err)
			}
		}
		set := view(a, snap, answers, nil)
		for _, vq := range set.Questions {
			if vq.ID == questionID && vq.Result != nil {
				out = AnswerResult{QuestionID: questionID, Result: *vq.Result,
					AnsweredCount: set.AnsweredCount, CorrectCount: set.CorrectCount, QuestionCount: set.QuestionCount}
				return nil
			}
		}
		return fmt.Errorf("answer to question %s in set %s was not stored", questionID, setID)
	})
	return out, err
}

// marked is one answered question, as the student's history remembers it.
type marked struct {
	topicID, questionID uuid.UUID
	correct             bool
}

// learn updates what the student's history says about the questions of one set that were just
// marked: the running score for each topic, and the missed-questions bank. A full exam has 180
// of them, so they go to the database together.
func learn(ctx context.Context, q db.Querier, profileID uuid.UUID, answers []marked) error {
	if len(answers) == 0 {
		return nil
	}
	var (
		topics       = make([]uuid.UUID, len(answers))
		correct      = make([]bool, len(answers))
		right, wrong []uuid.UUID
	)
	for i, a := range answers {
		topics[i], correct[i] = a.topicID, a.correct
		if a.correct {
			right = append(right, a.questionID)
		} else {
			wrong = append(wrong, a.questionID)
		}
	}
	if err := q.AddTopicStats(ctx, db.AddTopicStatsParams{ProfileID: profileID, TopicIds: topics, Correct: correct}); err != nil {
		return fmt.Errorf("update topic scores: %w", err)
	}
	if len(right) > 0 {
		if err := q.CreditMissedQuestions(ctx, db.CreditMissedQuestionsParams{ProfileID: profileID, QuestionIds: right}); err != nil {
			return fmt.Errorf("update missed bank: %w", err)
		}
	}
	if len(wrong) > 0 {
		if err := q.MarkQuestionsMissed(ctx, db.MarkQuestionsMissedParams{ProfileID: profileID, QuestionIds: wrong}); err != nil {
			return fmt.Errorf("add to missed bank: %w", err)
		}
	}
	return nil
}

// Finish closes a set. Finishing a finished set changes nothing.
func (p *Practice) Finish(ctx context.Context, c Caller, id uuid.UUID) (PracticeSet, error) {
	o, err := p.resolve(ctx, c)
	if err != nil {
		return PracticeSet{}, err
	}
	if err := refuseDuringMock(ctx, p.store, o.profileID, p.now()); err != nil {
		return PracticeSet{}, err
	}
	var out PracticeSet
	err = p.store.InTx(ctx, func(q db.Querier) error {
		a, _, err := open(ctx, q, o, id, true)
		if err != nil {
			return err
		}
		if a.Status == "in_progress" {
			if err := q.FinishAttempt(ctx, id); err != nil {
				return fmt.Errorf("finish set: %w", err)
			}
			if err := q.SetAttemptSubjectScore(ctx, id); err != nil {
				return fmt.Errorf("score set subject: %w", err)
			}
		}
		out, err = p.load(ctx, q, o, id)
		return err
	})
	return out, err
}

// List returns one page of the student's sets, newest first, and the cursor for the next.
func (p *Practice) List(ctx context.Context, c Caller, status string, limit int, cursor string) ([]PracticeSetSummary, string, error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return nil, "", err
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}
	if status == "" {
		status = "in_progress"
	}
	arg := db.ListPracticeSetsParams{ProfileID: &profileID, Statuses: []string{status}, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", Invalid(FieldError{Field: "cursor", Message: "That cursor is not valid."})
		}
		arg.BeforeStartedAt, arg.BeforeID = &at, &id
	}
	rows, err := p.store.ListPracticeSets(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list practice sets: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.StartedAt, last.ID)
	}
	out := make([]PracticeSetSummary, 0, len(rows))
	for _, r := range rows {
		s := PracticeSetSummary{ID: r.ID, Status: r.Status, ExamCode: r.ExamCode, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
			QuestionCount: int(r.QuestionCount), AnsweredCount: int(r.AnsweredCount), StartedAt: r.StartedAt, FinishedAt: r.SubmittedAt}
		if r.CorrectCount != nil {
			s.CorrectCount = int(*r.CorrectCount)
		}
		out = append(out, s)
	}
	return out, next, nil
}

func encodeCursor(at time.Time, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + "|" + id.String()))
}

func decodeCursor(c string) (time.Time, uuid.UUID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	at, idText, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, uuid.Nil, errors.New("malformed cursor")
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(idText)
	return t, id, err
}

// ClaimGuest moves a guest trial's sets into the student's account and credits their history
// with the answers given. It returns how many sets moved; an unknown, expired or already
// claimed token moves none.
func (p *Practice) ClaimGuest(ctx context.Context, c Caller, token string) (int, error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return 0, err
	}
	moved := 0
	err = p.store.InTx(ctx, func(q db.Querier) error {
		g, err := q.LockGuestSessionByTokenHash(ctx, hashToken(token))
		if store.NotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock guest session: %w", err)
		}
		if g.ClaimedBy != nil || !g.ExpiresAt.After(p.now()) {
			return nil
		}
		ids, err := q.ListGuestAttemptIDs(ctx, &g.ID)
		if err != nil {
			return fmt.Errorf("list guest sets: %w", err)
		}
		guest := owner{guestID: &g.ID}
		for _, id := range ids {
			_, snap, err := open(ctx, q, guest, id, true)
			if err != nil {
				return err
			}
			answers, err := q.ListAttemptAnswers(ctx, id)
			if err != nil {
				return fmt.Errorf("list answers: %w", err)
			}
			topics := map[uuid.UUID]uuid.UUID{}
			for _, sq := range snap.Questions {
				topics[sq.ID] = sq.TopicID
			}
			var learned []marked
			for _, ans := range answers {
				if ans.AnsweredAt == nil || ans.IsCorrect == nil {
					continue
				}
				learned = append(learned, marked{topics[ans.QuestionID], ans.QuestionID, *ans.IsCorrect})
			}
			if err := learn(ctx, q, profileID, learned); err != nil {
				return err
			}
		}
		if err := q.ReassignGuestAttempts(ctx, db.ReassignGuestAttemptsParams{GuestSessionID: &g.ID, ProfileID: &profileID}); err != nil {
			return fmt.Errorf("move guest sets: %w", err)
		}
		if err := q.MoveGuestUsageToProfile(ctx, db.MoveGuestUsageToProfileParams{GuestSessionID: g.ID, ProfileID: profileID}); err != nil {
			return fmt.Errorf("move guest activity: %w", err)
		}
		if err := q.MarkGuestSessionClaimed(ctx, db.MarkGuestSessionClaimedParams{ID: g.ID, ClaimedBy: &profileID}); err != nil {
			return fmt.Errorf("mark guest session claimed: %w", err)
		}
		moved = len(ids)
		return nil
	})
	return moved, err
}

// StudyBank counts the student's missed and saved questions in a subject.
func (p *Practice) StudyBank(ctx context.Context, c Caller, examCode, subjectSlug string) (missed, bookmarked int, err error) {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return 0, 0, err
	}
	ref, err := p.subject(ctx, examCode, subjectSlug)
	if err != nil {
		return 0, 0, err
	}
	row, err := p.store.CountStudyBank(ctx, db.CountStudyBankParams{ProfileID: profileID, SubjectID: ref.subjectID})
	if err != nil {
		return 0, 0, fmt.Errorf("count study bank: %w", err)
	}
	return int(row.Missed), int(row.Bookmarked), nil
}

// SetBookmark saves or removes a question for the student.
func (p *Practice) SetBookmark(ctx context.Context, c Caller, questionID uuid.UUID, saved bool) error {
	profileID, err := p.student(ctx, c)
	if err != nil {
		return err
	}
	if !saved {
		if err := p.store.DeleteBookmark(ctx, db.DeleteBookmarkParams{ProfileID: profileID, QuestionID: questionID}); err != nil {
			return fmt.Errorf("remove bookmark: %w", err)
		}
		return nil
	}
	exists, err := p.store.QuestionExists(ctx, questionID)
	if err != nil {
		return fmt.Errorf("check question: %w", err)
	}
	// Only a question the student has met can be saved, so saving is no way to pick one out.
	served, err := p.store.StudentWasServedQuestion(ctx, db.StudentWasServedQuestionParams{ProfileID: profileID, QuestionID: questionID})
	if err != nil {
		return fmt.Errorf("check question was served: %w", err)
	}
	if !exists || !served {
		return NotFound("That question")
	}
	if err := p.store.PutBookmark(ctx, db.PutBookmarkParams{ProfileID: profileID, QuestionID: questionID}); err != nil {
		return fmt.Errorf("save bookmark: %w", err)
	}
	return nil
}
