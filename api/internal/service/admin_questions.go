package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/content"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Question statuses.
const (
	StatusDraft     = "draft"
	StatusInReview  = "in_review"
	StatusPublished = "published"
	StatusRetired   = "retired"
)

// TypeObjective is the only question type that can be created for now.
const TypeObjective = "objective"

const (
	// DuplicateThreshold is how alike two normalised stems must be (pg_trgm similarity, 0 to 1)
	// to be called likely duplicates.
	DuplicateThreshold = 0.6
	maxDuplicates      = 10
	maxRevisionsShown  = 20
	stemExcerptRunes   = 140
)

// OptionInput is one answer option as staff write it.
type OptionInput struct {
	Label, Body string
	Lang, Dir   *string
	IsCorrect   bool
}

// QuestionInput is the whole content of a question, as sent to create or replace one.
type QuestionInput struct {
	SubjectSlug       string
	TopicID           *uuid.UUID
	ExamCode          *string
	Year              *int
	Type              string
	Stem, Lang, Dir   string
	PassageID         *uuid.UUID
	Difficulty        int
	Explanation       string
	Source, Licence   string
	Options           []OptionInput
	subjectID, examID uuid.UUID
}

// AdminOption is an option in the staff view, key included.
type AdminOption struct {
	ID          uuid.UUID
	Label, Body string
	Lang, Dir   *string
	IsCorrect   bool
}

// PersonRef names a person without saying anything else about them.
type PersonRef struct {
	ID        uuid.UUID
	FirstName string
}

// QuestionRevision is an earlier version of a question.
type QuestionRevision struct {
	ID            int64
	ChangedByName string
	CreatedAt     time.Time
}

// ReviewNote is why a draft was last sent back from review.
type ReviewNote struct {
	Note, ByName string
	At           time.Time
}

// AdminQuestion is the staff view of a question: everything, the answer key included.
type AdminQuestion struct {
	ID                       uuid.UUID
	Status, Type             string
	SubjectSlug, SubjectName string
	TopicID                  *uuid.UUID
	TopicName                string
	ExamCode                 *string
	Year                     *int
	Stem, Lang, Dir          string
	Passage                  *Passage
	Difficulty               int
	Explanation              string
	Source, Licence          string
	IsSample                 bool
	Options                  []AdminOption
	CreatedBy, ReviewedBy    *PersonRef
	CreatedAt, UpdatedAt     time.Time
	PublishedAt              *time.Time
	ReviewNote               *ReviewNote
	Revisions                []QuestionRevision
}

// AdminQuestionSummary is one row of the staff question list.
type AdminQuestionSummary struct {
	ID                       uuid.UUID
	Status, Type             string
	SubjectSlug, SubjectName string
	TopicID                  *uuid.UUID
	TopicName                string
	ExamCode                 *string
	Year                     *int
	StemExcerpt              string
	IsSample                 bool
	CreatedByName            string
	UpdatedAt                time.Time
}

// QuestionFilter narrows the staff question list. Empty fields match everything.
type QuestionFilter struct {
	Status, SubjectSlug, ExamCode, Search string
	TopicID                               *uuid.UUID
	Year                                  *int
	Mine                                  bool
	Limit                                 int
	Cursor                                string
}

// QuestionDuplicate is a question that looks like another.
type QuestionDuplicate struct {
	ID          uuid.UUID
	Status      string
	StemExcerpt string
	Similarity  float64
}

// TransitionResult is the outcome of moving one question in a bulk request.
type TransitionResult struct {
	ID     uuid.UUID
	Status string
	Err    *Error
}

// questionState is a question's content at one moment. It is what a revision stores and what
// the audit log records before and after a change.
type questionState struct {
	SubjectSlug string        `json:"subjectSlug"`
	TopicID     *uuid.UUID    `json:"topicId"`
	ExamID      *uuid.UUID    `json:"examId"`
	Year        *int32        `json:"year"`
	Type        string        `json:"type"`
	Stem        string        `json:"stem"`
	Lang        string        `json:"lang"`
	Dir         string        `json:"dir"`
	PassageID   *uuid.UUID    `json:"passageId"`
	Difficulty  int16         `json:"difficulty"`
	Explanation string        `json:"explanation"`
	Status      string        `json:"status"`
	Source      string        `json:"source"`
	Licence     string        `json:"licence"`
	Options     []optionState `json:"options"`
}

type optionState struct {
	ID        uuid.UUID `json:"id"`
	Label     string    `json:"label"`
	Body      string    `json:"body"`
	Lang      *string   `json:"lang,omitempty"`
	Dir       *string   `json:"dir,omitempty"`
	IsCorrect bool      `json:"isCorrect"`
}

// missing lists what stops a question from being sent for review or published: a topic, an
// explanation, two to five options and exactly one of them correct, a source and a licence.
func (s questionState) missing() []FieldError {
	var out []FieldError
	if s.TopicID == nil {
		out = append(out, FieldError{"topicId", "Choose a topic."})
	}
	if strings.TrimSpace(s.Explanation) == "" {
		out = append(out, FieldError{"explanation", "Write an explanation of the answer."})
	}
	if strings.TrimSpace(s.Source) == "" {
		out = append(out, FieldError{"source", "Say where the question comes from."})
	}
	if strings.TrimSpace(s.Licence) == "" {
		out = append(out, FieldError{"licence", "Say what allows Edumart to use the question."})
	}
	correct := 0
	for _, o := range s.Options {
		if strings.TrimSpace(o.Body) == "" {
			out = append(out, FieldError{"options", "Option " + o.Label + " is empty."})
		}
		if o.IsCorrect {
			correct++
		}
	}
	if n := len(s.Options); n < 2 || n > 5 {
		out = append(out, FieldError{"options", "Give between two and five options."})
	}
	if correct != 1 {
		out = append(out, FieldError{"options", "Mark exactly one option as the correct answer."})
	}
	return out
}

func loadState(ctx context.Context, q db.Querier, row db.LockQuestionRow) (questionState, error) {
	s := questionState{
		SubjectSlug: row.SubjectSlug, TopicID: row.TopicID, ExamID: row.ExamID, Year: row.Year, Type: row.Type,
		Stem: row.Stem, Lang: row.Lang, Dir: row.Dir, PassageID: row.PassageID, Difficulty: row.Difficulty,
		Explanation: row.Explanation, Status: row.Status, Source: row.Source, Licence: row.Licence,
		Options: []optionState{},
	}
	opts, err := q.GetOptionsWithKeys(ctx, []uuid.UUID{row.ID})
	if err != nil {
		return s, fmt.Errorf("list options of %s: %w", row.ID, err)
	}
	for _, o := range opts {
		s.Options = append(s.Options, optionState{ID: o.ID, Label: o.Label, Body: o.Body, Lang: o.Lang, Dir: o.Dir, IsCorrect: o.IsCorrect})
	}
	return s, nil
}

func lockQuestion(ctx context.Context, q db.Querier, id uuid.UUID) (db.LockQuestionRow, questionState, error) {
	row, err := q.LockQuestion(ctx, id)
	if store.NotFound(err) {
		return row, questionState{}, NotFound("That question")
	}
	if err != nil {
		return row, questionState{}, fmt.Errorf("lock question %s: %w", id, err)
	}
	state, err := loadState(ctx, q, row)
	return row, state, err
}

// check validates a question's content against the rules that hold in every status and
// against the catalogue, and fills in the ids the slugs stand for. A draft may be unfinished:
// what review needs is checked separately by questionState.missing.
func (a *Admin) check(ctx context.Context, in *QuestionInput) error {
	if in.Type != TypeObjective {
		return Invalid(FieldError{"type", "Only objective questions are supported for now. Theory and practical questions are not supported yet."})
	}
	var fields []FieldError
	in.Stem = strings.TrimSpace(in.Stem)
	in.Source, in.Licence = strings.TrimSpace(in.Source), strings.TrimSpace(in.Licence)
	if in.Stem == "" {
		fields = append(fields, FieldError{"stem", "Write the question."})
	}
	if in.Source == "" {
		fields = append(fields, FieldError{"source", "Say where the question comes from."})
	}
	if in.Licence == "" {
		fields = append(fields, FieldError{"licence", "Say what allows Edumart to use the question."})
	}
	if in.Dir != "ltr" && in.Dir != "rtl" {
		fields = append(fields, FieldError{"dir", "Direction is ltr or rtl."})
	}
	if in.Difficulty < 1 || in.Difficulty > 3 {
		fields = append(fields, FieldError{"difficulty", "Difficulty is 1 (easy), 2 (medium) or 3 (hard)."})
	}
	if in.Year != nil && (*in.Year < 1970 || *in.Year > 2100) {
		fields = append(fields, FieldError{"year", "Enter a valid year."})
	}
	fields = append(fields, checkOptions(in.Options)...)

	subjects, err := a.store.ListSubjectsBySlugs(ctx, []string{in.SubjectSlug})
	if err != nil {
		return fmt.Errorf("get subject %q: %w", in.SubjectSlug, err)
	}
	if len(subjects) == 0 {
		return Invalid(append(fields, FieldError{"subjectSlug", "That subject does not exist."})...)
	}
	in.subjectID = subjects[0].ID
	ids := []uuid.UUID{in.subjectID}

	if in.TopicID != nil {
		topics, err := a.store.ListTopicsForSubjects(ctx, ids)
		if err != nil {
			return fmt.Errorf("list topics of %q: %w", in.SubjectSlug, err)
		}
		found := false
		for _, t := range topics {
			found = found || t.ID == *in.TopicID
		}
		if !found {
			fields = append(fields, FieldError{"topicId", "That topic does not belong to this subject."})
		}
	}
	if in.ExamCode != nil {
		pairs, err := a.store.ListExamSubjectPairs(ctx, ids)
		if err != nil {
			return fmt.Errorf("list exams of %q: %w", in.SubjectSlug, err)
		}
		found := false
		for _, p := range pairs {
			if p.ExamCode == *in.ExamCode {
				in.examID, found = p.ExamID, true
			}
		}
		if !found {
			fields = append(fields, FieldError{"examCode", "That exam does not exist or does not offer this subject."})
		}
	}
	if in.PassageID != nil {
		subjectID, err := a.store.GetPassageSubject(ctx, *in.PassageID)
		switch {
		case store.NotFound(err):
			fields = append(fields, FieldError{"passageId", "That passage does not exist."})
		case err != nil:
			return fmt.Errorf("get passage %s: %w", *in.PassageID, err)
		case subjectID != in.subjectID:
			fields = append(fields, FieldError{"passageId", "That passage belongs to another subject."})
		}
	}
	if len(fields) > 0 {
		return Invalid(fields...)
	}
	return nil
}

// checkOptions applies the rules the options table itself enforces, so a bad request gets a
// useful answer rather than a database error.
func checkOptions(options []OptionInput) []FieldError {
	var fields []FieldError
	seen := map[string]bool{}
	correct := 0
	for i := range options {
		o := &options[i]
		o.Body = strings.TrimSpace(o.Body)
		switch {
		case len(o.Label) != 1 || !strings.Contains("ABCDE", o.Label):
			fields = append(fields, FieldError{"options", "Option labels are A, B, C, D and E."})
		case seen[o.Label]:
			fields = append(fields, FieldError{"options", "Option " + o.Label + " appears twice."})
		}
		seen[o.Label] = true
		if o.Body == "" {
			fields = append(fields, FieldError{"options", "Option " + o.Label + " is empty."})
		}
		if o.Dir != nil && *o.Dir != "ltr" && *o.Dir != "rtl" {
			fields = append(fields, FieldError{"options", "Direction is ltr or rtl."})
		}
		if o.IsCorrect {
			correct++
		}
	}
	if len(options) > 5 {
		fields = append(fields, FieldError{"options", "A question has at most five options."})
	}
	if correct > 1 {
		fields = append(fields, FieldError{"options", "Only one option can be the correct answer."})
	}
	return fields
}

func (in QuestionInput) state(status string) questionState {
	s := questionState{TopicID: in.TopicID, Explanation: in.Explanation, Status: status, Source: in.Source, Licence: in.Licence}
	for _, o := range in.Options {
		s.Options = append(s.Options, optionState{Label: o.Label, Body: o.Body, IsCorrect: o.IsCorrect})
	}
	return s
}

func int32p(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v) //nolint:gosec // callers range-check the value first
	return &n
}

func nilIfZero(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// writeOptions makes the question's options match the input without ever replacing a row:
// attempts point at option ids. The correct flag is cleared first so the one-correct-option
// index never sees two, and an option left out is deleted only if no answer refers to it.
func writeOptions(ctx context.Context, q db.Querier, questionID uuid.UUID, options []OptionInput) error {
	if err := q.ClearCorrectOption(ctx, questionID); err != nil {
		return fmt.Errorf("clear correct option: %w", err)
	}
	labels := make([]string, 0, len(options))
	for _, o := range options {
		labels = append(labels, o.Label)
	}
	if err := q.DeleteOptionsNotIn(ctx, db.DeleteOptionsNotInParams{QuestionID: questionID, Labels: labels}); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return &Error{Code: CodeConflict, Message: "That option has been answered by students and cannot be removed."}
		}
		return fmt.Errorf("remove options: %w", err)
	}
	for _, o := range options {
		if err := q.UpsertOption(ctx, db.UpsertOptionParams{
			QuestionID: questionID, Label: o.Label, Body: o.Body, Lang: o.Lang, Dir: o.Dir, IsCorrect: o.IsCorrect,
		}); err != nil {
			return fmt.Errorf("save option %s: %w", o.Label, err)
		}
	}
	return nil
}

// CreateQuestion saves a new draft. Editors and admins.
func (a *Admin) CreateQuestion(ctx context.Context, who auth.Identity, in QuestionInput) (AdminQuestion, error) {
	actor, role, err := a.staff(ctx, who, RoleEditor)
	if err != nil {
		return AdminQuestion{}, err
	}
	if err := a.check(ctx, &in); err != nil {
		return AdminQuestion{}, err
	}
	norm := content.Normalise(in.Stem)
	var id uuid.UUID
	err = a.store.InTx(ctx, func(q db.Querier) error {
		var err error
		id, err = q.InsertQuestion(ctx, db.InsertQuestionParams{
			SubjectID: in.subjectID, TopicID: in.TopicID, ExamID: nilIfZero(in.examID), Year: int32p(in.Year), Type: in.Type,
			Stem: in.Stem, Lang: in.Lang, Dir: in.Dir, PassageID: in.PassageID, Difficulty: int16(in.Difficulty), //nolint:gosec // checked to be 1..3
			Explanation: in.Explanation, Source: in.Source, Licence: in.Licence,
			StemNorm: norm, StemHash: content.Hash(norm), CreatedBy: &actor.ID,
		})
		if err != nil {
			return fmt.Errorf("insert question: %w", err)
		}
		if err := writeOptions(ctx, q, id, in.Options); err != nil {
			return err
		}
		_, after, err := lockQuestion(ctx, q, id)
		if err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{Actor: &actor.ID, Role: role, Action: "question.create", EntityType: "question", EntityID: id.String(), After: after})
	})
	if err != nil {
		return AdminQuestion{}, err
	}
	return a.question(ctx, id)
}

// UpdateQuestion replaces a question's content and keeps the previous version as a revision.
// A draft or a question in review: editors and admins. A published question: reviewers and
// admins, and it stays published. A retired question cannot be changed.
func (a *Admin) UpdateQuestion(ctx context.Context, who auth.Identity, id uuid.UUID, in QuestionInput) (AdminQuestion, error) {
	actor, _, err := a.staff(ctx, who, anyStaff...)
	if err != nil {
		return AdminQuestion{}, err
	}
	if err := a.check(ctx, &in); err != nil {
		return AdminQuestion{}, err
	}
	norm := content.Normalise(in.Stem)
	err = a.store.InTx(ctx, func(q db.Querier) error {
		row, before, err := lockQuestion(ctx, q, id)
		if err != nil {
			return err
		}
		var role string
		var ok bool
		switch row.Status {
		case StatusDraft, StatusInReview:
			role, ok = roleFor(actor, RoleEditor)
		case StatusPublished:
			if role, ok = roleFor(actor, RoleReviewer); ok {
				// A correction must leave the question fit to stay published.
				if missing := in.state(row.Status).missing(); len(missing) > 0 {
					return Invalid(missing...)
				}
			}
		default:
			return &Error{Code: CodeConflict, Message: "A retired question cannot be changed. Move it back to draft first."}
		}
		if !ok {
			return errNotStaff
		}
		if in.Type != row.Type {
			return Invalid(FieldError{"type", "A question's type cannot be changed."})
		}
		snapshot, err := json.Marshal(before)
		if err != nil {
			return fmt.Errorf("encode revision: %w", err)
		}
		if err := q.InsertQuestionRevision(ctx, db.InsertQuestionRevisionParams{QuestionID: id, Snapshot: snapshot, ChangedBy: &actor.ID}); err != nil {
			return fmt.Errorf("save revision: %w", err)
		}
		if err := q.UpdateQuestion(ctx, db.UpdateQuestionParams{
			ID: id, SubjectID: in.subjectID, TopicID: in.TopicID, ExamID: nilIfZero(in.examID), Year: int32p(in.Year),
			Stem: in.Stem, Lang: in.Lang, Dir: in.Dir, PassageID: in.PassageID, Difficulty: int16(in.Difficulty), //nolint:gosec // checked to be 1..3
			Explanation: in.Explanation, Source: in.Source, Licence: in.Licence, StemNorm: norm, StemHash: content.Hash(norm),
		}); err != nil {
			return fmt.Errorf("update question: %w", err)
		}
		if err := writeOptions(ctx, q, id, in.Options); err != nil {
			return err
		}
		_, after, err := lockQuestion(ctx, q, id)
		if err != nil {
			return err
		}
		return audit(ctx, q, auditEntry{Actor: &actor.ID, Role: role, Action: "question.update", EntityType: "question", EntityID: id.String(), Before: before, After: after})
	})
	if err != nil {
		return AdminQuestion{}, err
	}
	return a.question(ctx, id)
}

// transitionRole decides whether this person may move this question from one status to
// another, and under which role. It is the whole review workflow in one place.
func transitionRole(actor Profile, from, to string, createdBy *uuid.UUID) (string, *Error) {
	var allowed string
	switch {
	case from == StatusDraft && to == StatusInReview:
		allowed = RoleEditor
	case from == StatusInReview && to == StatusPublished:
		if actor.HasRole(RoleReviewer) && (createdBy == nil || *createdBy != actor.ID) {
			return RoleReviewer, nil
		}
		// Only an admin may publish their own work, and the audit log says it was as admin.
		if actor.HasRole(RoleAdmin) {
			return RoleAdmin, nil
		}
		if actor.HasRole(RoleReviewer) {
			return "", &Error{Code: CodeForbidden, Message: "You cannot publish a question you wrote. Ask another reviewer."}
		}
		return "", errNotStaff
	case from == StatusInReview && to == StatusDraft,
		from == StatusPublished && to == StatusRetired,
		from == StatusRetired && to == StatusDraft:
		allowed = RoleReviewer
	default:
		return "", &Error{Code: CodeConflict, Message: fmt.Sprintf("A question that is %s cannot be moved to %s.", statusWords[from], statusWords[to])}
	}
	role, ok := roleFor(actor, allowed)
	if !ok {
		return "", errNotStaff
	}
	return role, nil
}

var statusWords = map[string]string{
	StatusDraft: "a draft", StatusInReview: "in review", StatusPublished: "published", StatusRetired: "retired",
}

func (a *Admin) transition(ctx context.Context, actor Profile, id uuid.UUID, to, note string) error {
	note = strings.TrimSpace(note)
	if _, ok := statusWords[to]; !ok {
		return Invalid(FieldError{"to", "That is not a status."})
	}
	return a.store.InTx(ctx, func(q db.Querier) error {
		row, state, err := lockQuestion(ctx, q, id)
		if err != nil {
			return err
		}
		role, refused := transitionRole(actor, row.Status, to, row.CreatedBy)
		if refused != nil {
			return refused
		}
		switch {
		case to == StatusInReview || to == StatusPublished:
			if missing := state.missing(); len(missing) > 0 {
				return &Error{Code: CodeValidation, Message: "This question is not complete yet.", Fields: missing}
			}
		case row.Status == StatusInReview && to == StatusDraft && note == "":
			return Invalid(FieldError{"note", "Say what needs to change before sending a question back."})
		}
		arg := db.SetQuestionStatusParams{ID: id, Status: to}
		if to == StatusPublished {
			arg.ReviewedBy = &actor.ID
		}
		if err := q.SetQuestionStatus(ctx, arg); err != nil {
			return fmt.Errorf("set status of %s: %w", id, err)
		}
		after := map[string]any{"status": to}
		if note != "" {
			after["note"] = note
		}
		return audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "question.transition", EntityType: "question", EntityID: id.String(),
			Before: map[string]any{"status": row.Status}, After: after,
		})
	})
}

// TransitionQuestion moves one question through the review workflow.
func (a *Admin) TransitionQuestion(ctx context.Context, who auth.Identity, id uuid.UUID, to, note string) (AdminQuestion, error) {
	actor, _, err := a.staff(ctx, who, anyStaff...)
	if err != nil {
		return AdminQuestion{}, err
	}
	if err := a.transition(ctx, actor, id, to, note); err != nil {
		return AdminQuestion{}, err
	}
	return a.question(ctx, id)
}

// BulkTransition applies the same move to several questions, each in its own transaction, and
// reports what happened to each. One question's refusal does not stop the others.
func (a *Admin) BulkTransition(ctx context.Context, who auth.Identity, ids []uuid.UUID, to, note string) ([]TransitionResult, error) {
	actor, _, err := a.staff(ctx, who, anyStaff...)
	if err != nil {
		return nil, err
	}
	out := make([]TransitionResult, 0, len(ids))
	for _, id := range ids {
		r := TransitionResult{ID: id, Status: to}
		if err := a.transition(ctx, actor, id, to, note); err != nil {
			var se *Error
			if !errors.As(err, &se) {
				return nil, err
			}
			r.Err, r.Status = se, ""
		}
		out = append(out, r)
	}
	return out, nil
}

// Question returns the staff view of one question.
func (a *Admin) Question(ctx context.Context, who auth.Identity, id uuid.UUID) (AdminQuestion, error) {
	if _, _, err := a.staff(ctx, who, anyStaff...); err != nil {
		return AdminQuestion{}, err
	}
	return a.question(ctx, id)
}

func (a *Admin) question(ctx context.Context, id uuid.UUID) (AdminQuestion, error) {
	r, err := a.store.AdminGetQuestion(ctx, id)
	if store.NotFound(err) {
		return AdminQuestion{}, NotFound("That question")
	}
	if err != nil {
		return AdminQuestion{}, fmt.Errorf("get question %s: %w", id, err)
	}
	out := AdminQuestion{
		ID: r.ID, Status: r.Status, Type: r.Type, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
		TopicID: r.TopicID, TopicName: deref(r.TopicName), ExamCode: r.ExamCode, Stem: r.Stem, Lang: r.Lang, Dir: r.Dir,
		Difficulty: int(r.Difficulty), Explanation: r.Explanation, Source: r.Source, Licence: r.Licence, IsSample: r.IsSample,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PublishedAt: r.PublishedAt,
		Options: []AdminOption{}, Revisions: []QuestionRevision{},
	}
	if r.Year != nil {
		y := int(*r.Year)
		out.Year = &y
	}
	if r.PassageID != nil {
		out.Passage = &Passage{ID: *r.PassageID, Title: deref(r.PassageTitle), Body: deref(r.PassageBody), Lang: deref(r.PassageLang), Dir: deref(r.PassageDir)}
	}
	if r.CreatedBy != nil {
		out.CreatedBy = &PersonRef{ID: *r.CreatedBy, FirstName: deref(r.CreatedByName)}
	}
	if r.ReviewedBy != nil {
		out.ReviewedBy = &PersonRef{ID: *r.ReviewedBy, FirstName: deref(r.ReviewedByName)}
	}
	opts, err := a.store.GetOptionsWithKeys(ctx, []uuid.UUID{id})
	if err != nil {
		return AdminQuestion{}, fmt.Errorf("list options of %s: %w", id, err)
	}
	for _, o := range opts {
		out.Options = append(out.Options, AdminOption{ID: o.ID, Label: o.Label, Body: o.Body, Lang: o.Lang, Dir: o.Dir, IsCorrect: o.IsCorrect})
	}
	revs, err := a.store.ListQuestionRevisions(ctx, db.ListQuestionRevisionsParams{QuestionID: id, MaxRows: maxRevisionsShown})
	if err != nil {
		return AdminQuestion{}, fmt.Errorf("list revisions of %s: %w", id, err)
	}
	for _, v := range revs {
		out.Revisions = append(out.Revisions, QuestionRevision{ID: v.ID, ChangedByName: deref(v.ChangedByName), CreatedAt: v.CreatedAt})
	}
	if r.Status == StatusDraft {
		note, err := a.store.GetLatestSendBack(ctx, id.String())
		switch {
		case store.NotFound(err):
		case err != nil:
			return AdminQuestion{}, fmt.Errorf("get review note of %s: %w", id, err)
		default:
			out.ReviewNote = &ReviewNote{Note: note.Note, ByName: deref(note.ByName), At: note.CreatedAt}
		}
	}
	return out, nil
}

// Questions returns one page of the staff question list, most recently changed first.
func (a *Admin) Questions(ctx context.Context, who auth.Identity, f QuestionFilter) ([]AdminQuestionSummary, string, error) {
	actor, _, err := a.staff(ctx, who, anyStaff...)
	if err != nil {
		return nil, "", err
	}
	limit := pageLimit(f.Limit, 20, 50)
	arg := db.AdminListQuestionsParams{TopicID: f.TopicID, Year: int32p(f.Year), MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if f.Status != "" {
		arg.Status = &f.Status
	}
	if f.SubjectSlug != "" {
		arg.SubjectSlug = &f.SubjectSlug
	}
	if f.ExamCode != "" {
		arg.ExamCode = &f.ExamCode
	}
	if f.Mine {
		arg.CreatedBy = &actor.ID
	}
	// The search runs on the normalised text, so case, accents' composition and punctuation in
	// what was typed do not matter. Normalising also removes the LIKE wildcards.
	if search := content.Normalise(f.Search); search != "" {
		arg.Search = &search
	}
	if f.Cursor != "" {
		at, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return nil, "", errBadCursor
		}
		arg.BeforeUpdatedAt, arg.BeforeID = &at, &id
	}
	rows, err := a.store.AdminListQuestions(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list questions: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.UpdatedAt, last.ID)
	}
	out := make([]AdminQuestionSummary, 0, len(rows))
	for _, r := range rows {
		s := AdminQuestionSummary{
			ID: r.ID, Status: r.Status, Type: r.Type, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
			TopicID: r.TopicID, TopicName: deref(r.TopicName), ExamCode: r.ExamCode,
			StemExcerpt: content.Excerpt(r.Stem, stemExcerptRunes), IsSample: r.IsSample,
			CreatedByName: deref(r.CreatedByName), UpdatedAt: r.UpdatedAt,
		}
		if r.Year != nil {
			y := int(*r.Year)
			s.Year = &y
		}
		out = append(out, s)
	}
	return out, next, nil
}

// Duplicates returns other questions in the same subject whose text is the same as this
// one's, or nearly so.
func (a *Admin) Duplicates(ctx context.Context, who auth.Identity, id uuid.UUID) ([]QuestionDuplicate, error) {
	if _, _, err := a.staff(ctx, who, anyStaff...); err != nil {
		return nil, err
	}
	r, err := a.store.AdminGetQuestion(ctx, id)
	if store.NotFound(err) {
		return nil, NotFound("That question")
	}
	if err != nil {
		return nil, fmt.Errorf("get question %s: %w", id, err)
	}
	norm := content.Normalise(r.Stem)
	rows, err := a.store.FindDuplicateQuestions(ctx, db.FindDuplicateQuestionsParams{
		StemNorm: norm, StemHash: content.Hash(norm), SubjectID: r.SubjectID, ExcludeID: &id,
		Threshold: DuplicateThreshold, MaxRows: maxDuplicates,
	})
	if err != nil {
		return nil, fmt.Errorf("find duplicates of %s: %w", id, err)
	}
	out := make([]QuestionDuplicate, 0, len(rows))
	for _, d := range rows {
		out = append(out, QuestionDuplicate{ID: d.ID, Status: d.Status, StemExcerpt: content.Excerpt(d.Stem, stemExcerptRunes), Similarity: float64(d.Similarity)})
	}
	return out, nil
}
