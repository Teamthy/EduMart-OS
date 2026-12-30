// Package seed loads the catalogue and the original sample questions. Running it again
// updates what it loaded before and never touches anything an admin created or changed.
package seed

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/content"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Every seeded question carries these, so it can never be mistaken for a real past question.
const (
	SampleSource  = "Edumart original sample question"
	SampleLicence = "Original work written for Edumart for testing; not a past examination question."
)

type catalogue struct {
	Exams []struct {
		Code, Name, Body string
	} `json:"exams"`
	Subjects []struct {
		Slug, Name, Group, Lang, Dir string
	} `json:"subjects"`
	ExamSubjects []struct {
		Exam, Subject, Name string
		Compulsory          bool
		Sort                int32
	} `json:"exam_subjects"`
	ExamConfigs []struct {
		Exam            string          `json:"exam"`
		Subject         *string         `json:"subject"`
		QuestionCount   int32           `json:"question_count"`
		DurationSeconds int32           `json:"duration_seconds"`
		DurationScope   string          `json:"duration_scope"`
		Scoring         json.RawMessage `json:"scoring"`
		Notes           string          `json:"notes"`
	} `json:"exam_configs"`
}

type subjectFile struct {
	Subject string `json:"subject"`
	Topics  []struct {
		Slug, Name string
	} `json:"topics"`
	Passages []struct {
		Key, Title, Body, Lang, Dir string
	} `json:"passages"`
	Questions []struct {
		Topic       string  `json:"topic"`
		Difficulty  int16   `json:"difficulty"`
		Passage     *string `json:"passage"`
		Lang        string  `json:"lang"`
		Dir         string  `json:"dir"`
		Stem        string  `json:"stem"`
		Answer      string  `json:"answer"`
		Explanation string  `json:"explanation"`
		Image       *struct {
			File          string `json:"file"`
			Alt           string `json:"alt"`
			Width, Height int32
		} `json:"image"`
		Options []struct {
			Label, Body string
			Lang, Dir   *string
		} `json:"options"`
	} `json:"questions"`
}

// Result counts what a run loaded.
type Result struct {
	Exams, Subjects, ExamSubjects, Topics, Questions int
}

// Tx runs a function in one database transaction.
type Tx interface {
	InTx(ctx context.Context, fn func(q db.Querier) error) error
}

// Run loads everything in files, in one transaction.
func Run(ctx context.Context, tx Tx, files fs.FS) (Result, error) {
	return run(ctx, tx, files, true)
}

// RunCatalogue loads the exams, subjects and topics without the sample questions.
func RunCatalogue(ctx context.Context, tx Tx, files fs.FS) (Result, error) {
	return run(ctx, tx, files, false)
}

func run(ctx context.Context, tx Tx, files fs.FS, samples bool) (Result, error) {
	var res Result
	err := tx.InTx(ctx, func(q db.Querier) error {
		var err error
		res, err = load(ctx, q, files, samples)
		return err
	})
	return res, err
}

// MediaPrefix marks a media asset whose bytes ship inside the binary with the seed data.
const MediaPrefix = "seed/"

var imageTypes = map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".webp": "image/webp"}

func seedImage(ctx context.Context, q db.Querier, files fs.FS, file, alt string, width, height int32) (uuid.UUID, error) {
	contentType, ok := imageTypes[path.Ext(file)]
	if !ok || path.Base(file) != file {
		return uuid.Nil, fmt.Errorf("image %q: unsupported name or type", file)
	}
	if alt == "" {
		return uuid.Nil, fmt.Errorf("image %q: a text description is required", file)
	}
	raw, err := fs.ReadFile(files, "media/"+file)
	if err != nil {
		return uuid.Nil, fmt.Errorf("read image %q: %w", file, err)
	}
	sum := sha256.Sum256(raw)
	id, err := q.UpsertMediaAsset(ctx, db.UpsertMediaAssetParams{
		StoragePath: MediaPrefix + file, ContentType: contentType, ByteSize: int64(len(raw)), Sha256: sum[:],
		Width: &width, Height: &height, AltText: alt,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("seed image %q: %w", file, err)
	}
	return id, nil
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

func load(ctx context.Context, q db.Querier, files fs.FS, samples bool) (Result, error) {
	var res Result
	raw, err := fs.ReadFile(files, "catalogue.json")
	if err != nil {
		return res, fmt.Errorf("read catalogue: %w", err)
	}
	var cat catalogue
	if err := json.Unmarshal(raw, &cat); err != nil {
		return res, fmt.Errorf("parse catalogue: %w", err)
	}

	exams := map[string]uuid.UUID{}
	for i, e := range cat.Exams {
		id, err := q.UpsertExam(ctx, db.UpsertExamParams{Code: e.Code, Name: e.Name, Body: e.Body, SortOrder: int32(i + 1)})
		if err != nil {
			return res, fmt.Errorf("seed exam %q: %w", e.Code, err)
		}
		exams[e.Code] = id
	}
	subjects := map[string]uuid.UUID{}
	for _, s := range cat.Subjects {
		id, err := q.UpsertSubject(ctx, db.UpsertSubjectParams{
			Slug: s.Slug, Name: s.Name, GroupCode: s.Group, Lang: orDefault(s.Lang, "en"), Dir: orDefault(s.Dir, "ltr"),
		})
		if err != nil {
			return res, fmt.Errorf("seed subject %q: %w", s.Slug, err)
		}
		subjects[s.Slug] = id
	}
	examSubjects := map[string]uuid.UUID{}
	for _, es := range cat.ExamSubjects {
		examID, ok := exams[es.Exam]
		subjectID, ok2 := subjects[es.Subject]
		if !ok || !ok2 {
			return res, fmt.Errorf("seed exam subject %s/%s: unknown exam or subject", es.Exam, es.Subject)
		}
		id, err := q.UpsertExamSubject(ctx, db.UpsertExamSubjectParams{
			ExamID: examID, SubjectID: subjectID, Name: es.Name, IsCompulsory: es.Compulsory, SortOrder: es.Sort,
		})
		if err != nil {
			return res, fmt.Errorf("seed exam subject %s/%s: %w", es.Exam, es.Subject, err)
		}
		examSubjects[es.Exam+"/"+es.Subject] = id
	}
	for _, c := range cat.ExamConfigs {
		examID, ok := exams[c.Exam]
		if !ok {
			return res, fmt.Errorf("seed exam config: unknown exam %q", c.Exam)
		}
		var esID *uuid.UUID
		if c.Subject != nil {
			id, ok := examSubjects[c.Exam+"/"+*c.Subject]
			if !ok {
				return res, fmt.Errorf("seed exam config: %s does not offer %q", c.Exam, *c.Subject)
			}
			esID = &id
		}
		if err := q.SeedExamConfig(ctx, db.SeedExamConfigParams{
			ExamID: examID, ExamSubjectID: esID, QuestionCount: c.QuestionCount, DurationSeconds: c.DurationSeconds,
			DurationScope: c.DurationScope, Scoring: c.Scoring, Notes: c.Notes,
		}); err != nil {
			return res, fmt.Errorf("seed exam config for %s: %w", c.Exam, err)
		}
	}
	res.Exams, res.Subjects, res.ExamSubjects = len(exams), len(subjects), len(examSubjects)

	names, err := fs.Glob(files, "subjects/*.json")
	if err != nil {
		return res, fmt.Errorf("list subject files: %w", err)
	}
	sort.Strings(names)
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return res, fmt.Errorf("read %s: %w", name, err)
		}
		var sf subjectFile
		if err := json.Unmarshal(raw, &sf); err != nil {
			return res, fmt.Errorf("parse %s: %w", name, err)
		}
		subjectID, ok := subjects[sf.Subject]
		if !ok {
			return res, fmt.Errorf("%s: subject %q is not in the catalogue", path.Base(name), sf.Subject)
		}
		topics := map[string]uuid.UUID{}
		for i, t := range sf.Topics {
			id, err := q.UpsertTopic(ctx, db.UpsertTopicParams{SubjectID: subjectID, Slug: t.Slug, Name: t.Name, SortOrder: int32(i + 1)})
			if err != nil {
				return res, fmt.Errorf("%s: seed topic %q: %w", sf.Subject, t.Slug, err)
			}
			if err := q.LinkTopicToExamSubjects(ctx, db.LinkTopicToExamSubjectsParams{TopicID: id, SubjectID: subjectID}); err != nil {
				return res, fmt.Errorf("%s: link topic %q: %w", sf.Subject, t.Slug, err)
			}
			topics[t.Slug] = id
			res.Topics++
		}
		if !samples {
			continue
		}
		passages := map[string]uuid.UUID{}
		for _, p := range sf.Passages {
			key := "sample:" + sf.Subject + ":passage:" + p.Key
			id, err := q.UpsertPassage(ctx, db.UpsertPassageParams{
				SubjectID: subjectID, Title: p.Title, Body: p.Body, Lang: orDefault(p.Lang, "en"), Dir: orDefault(p.Dir, "ltr"),
				Source: SampleSource, Licence: SampleLicence, ExternalKey: &key,
			})
			if err != nil {
				return res, fmt.Errorf("%s: seed passage %q: %w", sf.Subject, p.Key, err)
			}
			passages[p.Key] = id
		}
		for i, sq := range sf.Questions {
			where := fmt.Sprintf("%s question %d", sf.Subject, i+1)
			topicID, ok := topics[sq.Topic]
			if !ok {
				return res, fmt.Errorf("%s: unknown topic %q", where, sq.Topic)
			}
			var passageID *uuid.UUID
			if sq.Passage != nil {
				id, ok := passages[*sq.Passage]
				if !ok {
					return res, fmt.Errorf("%s: unknown passage %q", where, *sq.Passage)
				}
				passageID = &id
			}
			correct := 0
			for _, o := range sq.Options {
				if o.Label == sq.Answer {
					correct++
				}
			}
			if correct != 1 {
				return res, fmt.Errorf("%s: answer %q matches %d options", where, sq.Answer, correct)
			}
			var mediaID *uuid.UUID
			if sq.Image != nil {
				id, err := seedImage(ctx, q, files, sq.Image.File, sq.Image.Alt, sq.Image.Width, sq.Image.Height)
				if err != nil {
					return res, fmt.Errorf("%s: %w", where, err)
				}
				mediaID = &id
			}
			key := fmt.Sprintf("sample:%s:%02d", sf.Subject, i+1)
			normalised := content.Normalise(sq.Stem)
			id, err := q.UpsertSampleQuestion(ctx, db.UpsertSampleQuestionParams{
				SubjectID: subjectID, TopicID: &topicID, Stem: sq.Stem, Lang: orDefault(sq.Lang, "en"), Dir: orDefault(sq.Dir, "ltr"),
				PassageID: passageID, Difficulty: sq.Difficulty, Explanation: sq.Explanation,
				Source: SampleSource, Licence: SampleLicence, ExternalKey: &key,
				StemNorm: normalised, StemHash: content.Hash(normalised), MediaID: mediaID,
			})
			if err != nil {
				return res, fmt.Errorf("%s: %w", where, err)
			}
			if err := q.ClearCorrectOption(ctx, id); err != nil {
				return res, fmt.Errorf("%s: reset options: %w", where, err)
			}
			for _, o := range sq.Options {
				if err := q.UpsertOption(ctx, db.UpsertOptionParams{
					QuestionID: id, Label: o.Label, Body: o.Body, Lang: o.Lang, Dir: o.Dir, IsCorrect: o.Label == sq.Answer,
				}); err != nil {
					return res, fmt.Errorf("%s option %s: %w", where, o.Label, err)
				}
			}
			res.Questions++
		}
	}
	return res, nil
}
