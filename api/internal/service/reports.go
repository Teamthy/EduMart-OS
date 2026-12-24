package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Why a student can report a question. They match the CHECK on question_reports.reason.
const (
	ReportWrongAnswer    = "wrong_answer"
	ReportUnclear        = "unclear"
	ReportTypo           = "typo"
	ReportBadExplanation = "bad_explanation"
	ReportOther          = "other"
)

// The states of a report.
const (
	ReportOpen     = "open"
	ReportResolved = "resolved"
	ReportRejected = "rejected"
)

const (
	// maxOpenReports is how many unanswered reports one student may have waiting. It keeps a
	// single account from burying the reviewers' queue.
	maxOpenReports = 20
	// studentReportsShown is how many of their own reports a student is shown, newest first.
	studentReportsShown = 50
)

// QuestionReport is a student's report of a problem with a question, and the answer to it.
// The last four fields are for staff only.
type QuestionReport struct {
	ID, QuestionID                             uuid.UUID
	Reason, Note, Status, Resolution           string
	CreatedAt                                  time.Time
	ResolvedAt                                 *time.Time
	QuestionExcerpt, QuestionLang, QuestionDir string
	SubjectName                                string
	QuestionStatus, ReporterName, ResolverName string
	OpenForQuestion                            int
}

// ReportStore is the data question reports need.
type ReportStore interface {
	db.Querier
	InTx(ctx context.Context, fn func(q db.Querier) error) error
}

// Reports lets students report a problem with a question and follow what became of it. The
// staff side (the queue and the answer) is on Admin.
type Reports struct {
	store    ReportStore
	profiles ProfileResolver
}

// NewReports builds the service.
func NewReports(s ReportStore, p ProfileResolver) *Reports {
	return &Reports{store: s, profiles: p}
}

func validReason(r string) bool {
	switch r {
	case ReportWrongAnswer, ReportUnclear, ReportTypo, ReportBadExplanation, ReportOther:
		return true
	}
	return false
}

// Create files a report. The question must be one the student was actually given: an id
// alone is not enough, so reports cannot be aimed at questions someone has only guessed at
// or been told about. Reporting the same question again while the first report is still
// open returns that report.
func (r *Reports) Create(ctx context.Context, who auth.Identity, questionID uuid.UUID, reason, note string) (QuestionReport, error) {
	prof, err := r.profiles.Current(ctx, who)
	if err != nil {
		return QuestionReport{}, err
	}
	note = strings.TrimSpace(note)
	if !validReason(reason) {
		return QuestionReport{}, Invalid(FieldError{Field: "reason", Message: "Choose what is wrong with the question."})
	}
	if reason == ReportOther && note == "" {
		return QuestionReport{}, Invalid(FieldError{Field: "note", Message: "Tell us what is wrong."})
	}
	var id uuid.UUID
	err = r.store.InTx(ctx, func(q db.Querier) error {
		if err := q.LockProfileForReport(ctx, prof.ID); err != nil {
			return fmt.Errorf("lock profile: %w", err)
		}
		served, err := q.StudentWasServedQuestion(ctx, db.StudentWasServedQuestionParams{QuestionID: questionID, ProfileID: prof.ID})
		if err != nil {
			return fmt.Errorf("check question was served: %w", err)
		}
		if !served {
			return NotFound("That question")
		}
		existing, err := q.GetOpenReportByReporter(ctx, db.GetOpenReportByReporterParams{ReporterID: prof.ID, QuestionID: questionID})
		if err == nil {
			id = existing
			return nil
		}
		if !store.NotFound(err) {
			return fmt.Errorf("look up open report: %w", err)
		}
		open, err := q.CountOpenReportsByReporter(ctx, prof.ID)
		if err != nil {
			return fmt.Errorf("count open reports: %w", err)
		}
		if open >= maxOpenReports {
			return &Error{Code: CodeConflict, Message: "You have many reports waiting for an answer. Please wait for those before sending more."}
		}
		id, err = q.InsertQuestionReport(ctx, db.InsertQuestionReportParams{QuestionID: questionID, ReporterID: &prof.ID, Reason: reason, Note: note})
		if err != nil {
			return fmt.Errorf("insert report: %w", err)
		}
		return nil
	})
	if err != nil {
		return QuestionReport{}, err
	}
	return getReport(ctx, r.store, id)
}

// Mine returns the student's own reports, newest first.
func (r *Reports) Mine(ctx context.Context, who auth.Identity) ([]QuestionReport, error) {
	prof, err := r.profiles.Current(ctx, who)
	if err != nil {
		return nil, err
	}
	rows, err := r.store.ListReportsByReporter(ctx, db.ListReportsByReporterParams{ReporterID: prof.ID, MaxRows: studentReportsShown})
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	out := make([]QuestionReport, 0, len(rows))
	for _, x := range rows {
		out = append(out, QuestionReport{
			ID: x.ID, QuestionID: x.QuestionID, Reason: x.Reason, Note: x.Note, Status: x.Status, Resolution: x.Resolution,
			CreatedAt: x.CreatedAt, ResolvedAt: x.ResolvedAt, QuestionExcerpt: x.QuestionExcerpt, QuestionLang: x.QuestionLang,
			QuestionDir: x.QuestionDir, SubjectName: x.SubjectName, QuestionStatus: x.QuestionStatus,
		})
	}
	return out, nil
}

func getReport(ctx context.Context, q db.Querier, id uuid.UUID) (QuestionReport, error) {
	x, err := q.GetQuestionReport(ctx, id)
	if store.NotFound(err) {
		return QuestionReport{}, NotFound("That report")
	}
	if err != nil {
		return QuestionReport{}, fmt.Errorf("get report %s: %w", id, err)
	}
	return QuestionReport{
		ID: x.ID, QuestionID: x.QuestionID, Reason: x.Reason, Note: x.Note, Status: x.Status, Resolution: x.Resolution,
		CreatedAt: x.CreatedAt, ResolvedAt: x.ResolvedAt, QuestionExcerpt: x.QuestionExcerpt, QuestionLang: x.QuestionLang,
		QuestionDir: x.QuestionDir, SubjectName: x.SubjectName, QuestionStatus: x.QuestionStatus,
		ReporterName: deref(x.ReporterName), ResolverName: deref(x.ResolverName), OpenForQuestion: int(x.OpenForQuestion),
	}, nil
}

// ---- Staff side ----

// ReportFilter narrows the reviewers' queue.
type ReportFilter struct {
	Status     string
	QuestionID *uuid.UUID
	Limit      int
	Cursor     string
}

// Reports returns one page of students' reports: open ones oldest first, so the longest
// wait is answered first, and answered ones newest first. Reviewers and admins.
func (a *Admin) Reports(ctx context.Context, who auth.Identity, f ReportFilter) ([]QuestionReport, string, error) {
	if _, _, err := a.staff(ctx, who, RoleReviewer); err != nil {
		return nil, "", err
	}
	if f.Status == "" {
		f.Status = ReportOpen
	}
	limit := pageLimit(f.Limit, 20, 50)
	arg := db.AdminListReportsParams{Status: f.Status, QuestionID: f.QuestionID, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if f.Cursor != "" {
		at, id, err := decodeCursor(f.Cursor)
		if err != nil {
			return nil, "", errBadCursor
		}
		arg.CursorAt, arg.CursorID = &at, &id
	}
	rows, err := a.store.AdminListReports(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list reports: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	out := make([]QuestionReport, 0, len(rows))
	for _, x := range rows {
		out = append(out, QuestionReport{
			ID: x.ID, QuestionID: x.QuestionID, Reason: x.Reason, Note: x.Note, Status: x.Status, Resolution: x.Resolution,
			CreatedAt: x.CreatedAt, ResolvedAt: x.ResolvedAt, QuestionExcerpt: x.QuestionExcerpt, QuestionLang: x.QuestionLang,
			QuestionDir: x.QuestionDir, SubjectName: x.SubjectName, QuestionStatus: x.QuestionStatus,
			ReporterName: deref(x.ReporterName), ResolverName: deref(x.ResolverName), OpenForQuestion: int(x.OpenForQuestion),
		})
	}
	return out, next, nil
}

// ResolveReport answers a report: resolved (something was wrong and has been dealt with) or
// rejected (the question stands). The answer is what the student reads, so it is required.
// A report is answered once. Reviewers and admins.
func (a *Admin) ResolveReport(ctx context.Context, who auth.Identity, id uuid.UUID, outcome, resolution string) (QuestionReport, error) {
	actor, role, err := a.staff(ctx, who, RoleReviewer)
	if err != nil {
		return QuestionReport{}, err
	}
	resolution = strings.TrimSpace(resolution)
	if outcome != ReportResolved && outcome != ReportRejected {
		return QuestionReport{}, Invalid(FieldError{Field: "outcome", Message: "The outcome is resolved or rejected."})
	}
	if resolution == "" {
		return QuestionReport{}, Invalid(FieldError{Field: "resolution", Message: "Write a short answer for the student."})
	}
	var out QuestionReport
	err = a.store.InTx(ctx, func(q db.Querier) error {
		rep, err := q.LockQuestionReport(ctx, id)
		if store.NotFound(err) {
			return NotFound("That report")
		}
		if err != nil {
			return fmt.Errorf("lock report %s: %w", id, err)
		}
		if rep.Status != ReportOpen {
			return &Error{Code: CodeConflict, Message: "This report has already been answered."}
		}
		n, err := q.ResolveQuestionReport(ctx, db.ResolveQuestionReportParams{ID: id, Status: outcome, Resolution: resolution, ResolvedBy: &actor.ID})
		if err != nil {
			return fmt.Errorf("resolve report: %w", err)
		}
		if n != 1 {
			return fmt.Errorf("resolve report %s: %d rows changed", id, n)
		}
		if err := audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "report.resolve", EntityType: "question_report", EntityID: id.String(),
			Before: map[string]any{"status": rep.Status, "reason": rep.Reason, "questionId": rep.QuestionID},
			After:  map[string]any{"status": outcome, "resolution": resolution},
		}); err != nil {
			return err
		}
		out, err = getReport(ctx, q, id)
		return err
	})
	return out, err
}
