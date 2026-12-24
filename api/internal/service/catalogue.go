package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Exam is an exam Edumart covers.
type Exam struct {
	Code, Name, Body string
}

// ExamSubject is a subject as one exam offers it.
type ExamSubject struct {
	ID                 uuid.UUID
	Slug, Name, Group  string
	IsCompulsory       bool
	Lang, Dir          string
	PublishedQuestions int
}

// Topic is a syllabus topic.
type Topic struct {
	ID                 uuid.UUID
	Slug, Name         string
	PublishedQuestions int
}

// ExamFormat is the question count and timing in force for a paper.
type ExamFormat struct {
	QuestionCount   int
	DurationSeconds int
	DurationScope   string
	Verified        bool
}

// ExamSubjectDetail is one subject with its topics and format.
type ExamSubjectDetail struct {
	Exam    Exam
	Subject ExamSubject
	Topics  []Topic
	Format  *ExamFormat
	Years   []PaperYear
}

// PaperYear is a year the subject has published past-paper questions for.
type PaperYear struct {
	Year, PublishedQuestions int
}

// CatalogueStore is the data the catalogue needs.
type CatalogueStore interface {
	ListActiveExams(ctx context.Context) ([]db.ListActiveExamsRow, error)
	GetActiveExamByCode(ctx context.Context, code string) (db.GetActiveExamByCodeRow, error)
	ListExamSubjects(ctx context.Context, examID uuid.UUID) ([]db.ListExamSubjectsRow, error)
	GetExamSubjectBySlug(ctx context.Context, arg db.GetExamSubjectBySlugParams) (db.GetExamSubjectBySlugRow, error)
	ListTopicsForExamSubject(ctx context.Context, examSubjectID uuid.UUID) ([]db.ListTopicsForExamSubjectRow, error)
	GetActiveExamConfig(ctx context.Context, arg db.GetActiveExamConfigParams) (db.GetActiveExamConfigRow, error)
	ListPaperYears(ctx context.Context, arg db.ListPaperYearsParams) ([]db.ListPaperYearsRow, error)
}

// Catalogue answers questions about exams, subjects and topics. It is public.
type Catalogue struct {
	store CatalogueStore
}

// NewCatalogue builds the service.
func NewCatalogue(s CatalogueStore) *Catalogue { return &Catalogue{store: s} }

// Exams lists the active exams.
func (c *Catalogue) Exams(ctx context.Context) ([]Exam, error) {
	rows, err := c.store.ListActiveExams(ctx)
	if err != nil {
		return nil, fmt.Errorf("list exams: %w", err)
	}
	out := make([]Exam, 0, len(rows))
	for _, r := range rows {
		out = append(out, Exam{Code: r.Code, Name: r.Name, Body: r.Body})
	}
	return out, nil
}

func (c *Catalogue) exam(ctx context.Context, code string) (db.GetActiveExamByCodeRow, error) {
	e, err := c.store.GetActiveExamByCode(ctx, code)
	if store.NotFound(err) {
		return e, NotFound("That exam")
	}
	if err != nil {
		return e, fmt.Errorf("get exam %q: %w", code, err)
	}
	return e, nil
}

// Subjects lists an exam's subjects.
func (c *Catalogue) Subjects(ctx context.Context, examCode string) ([]ExamSubject, error) {
	e, err := c.exam(ctx, examCode)
	if err != nil {
		return nil, err
	}
	rows, err := c.store.ListExamSubjects(ctx, e.ID)
	if err != nil {
		return nil, fmt.Errorf("list subjects for %q: %w", examCode, err)
	}
	out := make([]ExamSubject, 0, len(rows))
	for _, r := range rows {
		out = append(out, ExamSubject{
			ID: r.ID, Slug: r.Slug, Name: r.Name, Group: r.GroupCode, IsCompulsory: r.IsCompulsory,
			Lang: r.Lang, Dir: r.Dir, PublishedQuestions: int(r.PublishedQuestions),
		})
	}
	return out, nil
}

// Subject returns one subject of an exam with its topics and format.
func (c *Catalogue) Subject(ctx context.Context, examCode, slug string) (ExamSubjectDetail, error) {
	var d ExamSubjectDetail
	e, err := c.exam(ctx, examCode)
	if err != nil {
		return d, err
	}
	r, err := c.store.GetExamSubjectBySlug(ctx, db.GetExamSubjectBySlugParams{ExamID: e.ID, Slug: slug})
	if store.NotFound(err) {
		return d, NotFound("That subject")
	}
	if err != nil {
		return d, fmt.Errorf("get subject %q in %q: %w", slug, examCode, err)
	}
	d.Exam = Exam{Code: e.Code, Name: e.Name, Body: e.Body}
	d.Subject = ExamSubject{
		ID: r.ID, Slug: r.Slug, Name: r.Name, Group: r.GroupCode, IsCompulsory: r.IsCompulsory,
		Lang: r.Lang, Dir: r.Dir, PublishedQuestions: int(r.PublishedQuestions),
	}
	topics, err := c.store.ListTopicsForExamSubject(ctx, r.ID)
	if err != nil {
		return d, fmt.Errorf("list topics for %q: %w", slug, err)
	}
	d.Topics = make([]Topic, 0, len(topics))
	for _, t := range topics {
		d.Topics = append(d.Topics, Topic{ID: t.ID, Slug: t.Slug, Name: t.Name, PublishedQuestions: int(t.PublishedQuestions)})
	}
	years, err := c.store.ListPaperYears(ctx, db.ListPaperYearsParams{SubjectID: r.SubjectID, ExamID: &e.ID})
	if err != nil {
		return d, fmt.Errorf("list paper years for %q: %w", slug, err)
	}
	d.Years = make([]PaperYear, 0, len(years))
	for _, y := range years {
		d.Years = append(d.Years, PaperYear{Year: int(y.Year), PublishedQuestions: int(y.PublishedQuestions)})
	}
	cfg, err := c.store.GetActiveExamConfig(ctx, db.GetActiveExamConfigParams{ExamID: e.ID, ExamSubjectID: &r.ID})
	switch {
	case store.NotFound(err):
	case err != nil:
		return d, fmt.Errorf("get format for %q: %w", slug, err)
	default:
		d.Format = &ExamFormat{
			QuestionCount: int(cfg.QuestionCount), DurationSeconds: int(cfg.DurationSeconds),
			DurationScope: cfg.DurationScope, Verified: cfg.Verification == "confirmed",
		}
	}
	return d, nil
}
