package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/content"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Import batch statuses this service sets.
const (
	ImportPreview   = "preview"
	ImportCommitted = "committed"
	ImportDiscarded = "discarded"
)

// Import row statuses, as shown to staff. Every row has exactly one.
const (
	RowValid     = "valid"
	RowError     = "error"
	RowDuplicate = "duplicate"
)

// ImportCounts says how a batch's rows divide up. Each row is counted once.
type ImportCounts struct {
	Total, Valid, Error, Duplicate int
}

// ImportBatch is one uploaded file and what became of it.
type ImportBatch struct {
	ID                       uuid.UUID
	Filename, Format, Status string
	Counts                   ImportCounts
	ImportedRows             int
	CreatedBy                *PersonRef
	CreatedAt, UpdatedAt     time.Time
}

// ImportDuplicate points at the question in the bank a row looks like.
type ImportDuplicate struct {
	ID          uuid.UUID
	Similarity  float64
	StemExcerpt string
	Status      string
}

// ImportRowView is one row of a batch as staff see it, answer included.
type ImportRowView struct {
	Number         int
	Status         string
	Question       content.ImportQuestion
	Errors         []content.FieldError
	DuplicateOf    *ImportDuplicate
	DuplicateOfRow *int
	QuestionID     *uuid.UUID
}

// storedRow is what import_rows.parsed holds: the question as read from the file, the ids its
// subject, topic and exam resolved to, and the earlier row it repeats, if any.
type storedRow struct {
	content.ImportQuestion
	SubjectID      *uuid.UUID `json:"subjectId,omitempty"`
	TopicID        *uuid.UUID `json:"topicId,omitempty"`
	ExamID         *uuid.UUID `json:"examId,omitempty"`
	DuplicateOfRow *int       `json:"duplicateOfRow,omitempty"`
}

// catalogueRefs is the part of the catalogue an import's rows refer to.
type catalogueRefs struct {
	subjects map[string]db.ListSubjectsBySlugsRow
	topics   map[uuid.UUID]map[string]uuid.UUID // subject id → topic slug → topic id
	exams    map[uuid.UUID]map[string]uuid.UUID // subject id → exam code → exam id
}

func (a *Admin) catalogueFor(ctx context.Context, rows []content.ImportRow) (catalogueRefs, error) {
	refs := catalogueRefs{subjects: map[string]db.ListSubjectsBySlugsRow{}, topics: map[uuid.UUID]map[string]uuid.UUID{}, exams: map[uuid.UUID]map[string]uuid.UUID{}}
	seen := map[string]bool{}
	var slugs []string
	for _, r := range rows {
		if s := r.Question.Subject; s != "" && !seen[s] {
			seen[s] = true
			slugs = append(slugs, s)
		}
	}
	if len(slugs) == 0 {
		return refs, nil
	}
	subjects, err := a.store.ListSubjectsBySlugs(ctx, slugs)
	if err != nil {
		return refs, fmt.Errorf("list subjects: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(subjects))
	for _, s := range subjects {
		refs.subjects[s.Slug] = s
		refs.topics[s.ID] = map[string]uuid.UUID{}
		refs.exams[s.ID] = map[string]uuid.UUID{}
		ids = append(ids, s.ID)
	}
	topics, err := a.store.ListTopicsForSubjects(ctx, ids)
	if err != nil {
		return refs, fmt.Errorf("list topics: %w", err)
	}
	for _, t := range topics {
		refs.topics[t.SubjectID][t.Slug] = t.ID
	}
	pairs, err := a.store.ListExamSubjectPairs(ctx, ids)
	if err != nil {
		return refs, fmt.Errorf("list exams: %w", err)
	}
	for _, p := range pairs {
		refs.exams[p.SubjectID][p.ExamCode] = p.ExamID
	}
	return refs, nil
}

// resolve checks a row against the catalogue and returns what will be stored for it. The
// field names in errors follow the file's own format.
func (refs catalogueRefs) resolve(row *content.ImportRow) storedRow {
	out := storedRow{ImportQuestion: row.Question}
	q := &out.ImportQuestion
	if q.Subject == "" {
		return out
	}
	subject, ok := refs.subjects[q.Subject]
	if !ok {
		row.Errors = append(row.Errors, content.FieldError{Field: "subject", Message: fmt.Sprintf("There is no subject called %q.", q.Subject)})
		return out
	}
	out.SubjectID = &subject.ID
	if q.Lang == "" {
		q.Lang = subject.Lang
	}
	if q.Dir == "" {
		q.Dir = subject.Dir
	}
	if q.Topic != "" {
		if id, ok := refs.topics[subject.ID][q.Topic]; ok {
			out.TopicID = &id
		} else {
			row.Errors = append(row.Errors, content.FieldError{Field: "topic", Message: fmt.Sprintf("%s has no topic called %q.", subject.Name, q.Topic)})
		}
	}
	if q.Exam != "" {
		if id, ok := refs.exams[subject.ID][q.Exam]; ok {
			out.ExamID = &id
		} else {
			row.Errors = append(row.Errors, content.FieldError{Field: "exam", Message: fmt.Sprintf("The exam %q does not exist or does not offer %s.", q.Exam, subject.Name)})
		}
	}
	return out
}

func fileRejected(message string) *Error {
	return &Error{Code: CodeValidation, Message: "The file could not be imported.", Fields: []FieldError{{Field: "content", Message: message}}}
}

// CreateImport checks a file and stores the result as a preview. Nothing reaches the question
// bank until the batch is committed. Editors and admins.
func (a *Admin) CreateImport(ctx context.Context, who auth.Identity, filename, format, text string) (ImportBatch, error) {
	actor, role, err := a.staff(ctx, who, RoleEditor)
	if err != nil {
		return ImportBatch{}, err
	}
	var rows []content.ImportRow
	switch format {
	case "csv":
		rows, err = content.ParseCSV(text)
	case "json":
		rows, err = content.ParseJSON(text)
	default:
		return ImportBatch{}, Invalid(FieldError{"format", "The format is csv or json."})
	}
	var fe *content.FileError
	if errors.As(err, &fe) {
		return ImportBatch{}, fileRejected(fe.Message)
	}
	if err != nil {
		return ImportBatch{}, fmt.Errorf("parse import: %w", err)
	}

	refs, err := a.catalogueFor(ctx, rows)
	if err != nil {
		return ImportBatch{}, err
	}
	type probe struct {
		N         int       `json:"n"`
		SubjectID uuid.UUID `json:"subject_id"`
		Norm      string    `json:"norm"`
		Hash      string    `json:"hash"`
	}
	stored := make([]storedRow, len(rows))
	index := make(map[int]int, len(rows)) // row number → position
	firstSeen := map[string]int{}         // subject and stem hash → first row with that text
	var probes []probe
	for i := range rows {
		stored[i] = refs.resolve(&rows[i])
		index[rows[i].Number] = i
		if len(rows[i].Errors) > 0 {
			continue
		}
		norm := content.Normalise(rows[i].Question.Stem)
		if norm == "" {
			continue
		}
		hash := hex.EncodeToString(content.Hash(norm))
		key := stored[i].SubjectID.String() + hash
		if first, ok := firstSeen[key]; ok {
			stored[i].DuplicateOfRow = &first
		} else {
			firstSeen[key] = rows[i].Number
		}
		probes = append(probes, probe{N: rows[i].Number, SubjectID: *stored[i].SubjectID, Norm: norm, Hash: hash})
	}

	type bankMatch struct {
		id         uuid.UUID
		similarity float32
	}
	matches := map[int]bankMatch{}
	if len(probes) > 0 {
		raw, err := json.Marshal(probes)
		if err != nil {
			return ImportBatch{}, fmt.Errorf("encode duplicate search: %w", err)
		}
		found, err := a.store.FindImportDuplicates(ctx, db.FindImportDuplicatesParams{Rows: raw, Threshold: DuplicateThreshold})
		if err != nil {
			return ImportBatch{}, fmt.Errorf("find duplicates: %w", err)
		}
		for _, f := range found {
			matches[int(f.RowNumber)] = bankMatch{id: f.ID, similarity: f.Similarity}
		}
	}

	type rowRecord struct {
		RowNumber           int                  `json:"row_number"`
		Raw                 json.RawMessage      `json:"raw"`
		Parsed              storedRow            `json:"parsed"`
		Errors              []content.FieldError `json:"errors"`
		DuplicateOf         *uuid.UUID           `json:"duplicate_of"`
		DuplicateSimilarity *float32             `json:"duplicate_similarity"`
	}
	counts := ImportCounts{Total: len(rows)}
	records := make([]rowRecord, 0, len(rows))
	for i, r := range rows {
		rec := rowRecord{RowNumber: r.Number, Raw: r.Raw, Parsed: stored[i], Errors: r.Errors}
		if m, ok := matches[r.Number]; ok {
			rec.DuplicateOf, rec.DuplicateSimilarity = &m.id, &m.similarity
		}
		switch {
		case len(r.Errors) > 0:
			counts.Error++
		case rec.DuplicateOf != nil || stored[i].DuplicateOfRow != nil:
			counts.Duplicate++
		default:
			counts.Valid++
		}
		records = append(records, rec)
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return ImportBatch{}, fmt.Errorf("encode import rows: %w", err)
	}

	var id uuid.UUID
	err = a.store.InTx(ctx, func(q db.Querier) error {
		var err error
		id, err = q.InsertImportBatch(ctx, db.InsertImportBatchParams{
			CreatedBy: &actor.ID, Filename: strings.TrimSpace(filename), Format: format,
			//nolint:gosec // a file has at most MaxImportRows rows
			TotalRows: int32(counts.Total), ValidRows: int32(counts.Valid), ErrorRows: int32(counts.Error), DuplicateRows: int32(counts.Duplicate),
		})
		if err != nil {
			return fmt.Errorf("insert import batch: %w", err)
		}
		if err := q.InsertImportRows(ctx, db.InsertImportRowsParams{BatchID: id, Rows: raw}); err != nil {
			return fmt.Errorf("insert import rows: %w", err)
		}
		return audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "import.create", EntityType: "import", EntityID: id.String(),
			After: map[string]any{"filename": strings.TrimSpace(filename), "format": format, "total": counts.Total, "valid": counts.Valid, "error": counts.Error, "duplicate": counts.Duplicate},
		})
	})
	if err != nil {
		return ImportBatch{}, err
	}
	return a.importBatch(ctx, a.store, id)
}

func (a *Admin) importBatch(ctx context.Context, q db.Querier, id uuid.UUID) (ImportBatch, error) {
	r, err := q.GetImportBatch(ctx, id)
	if store.NotFound(err) {
		return ImportBatch{}, NotFound("That import")
	}
	if err != nil {
		return ImportBatch{}, fmt.Errorf("get import %s: %w", id, err)
	}
	return toImportBatch(db.ListImportBatchesRow(r)), nil
}

func toImportBatch(r db.ListImportBatchesRow) ImportBatch {
	b := ImportBatch{
		ID: r.ID, Filename: r.Filename, Format: r.Format, Status: r.Status,
		Counts:       ImportCounts{Total: int(r.TotalRows), Valid: int(r.ValidRows), Error: int(r.ErrorRows), Duplicate: int(r.DuplicateRows)},
		ImportedRows: int(r.ImportedRows), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.CreatedBy != nil {
		b.CreatedBy = &PersonRef{ID: *r.CreatedBy, FirstName: deref(r.CreatedByName)}
	}
	return b
}

// Imports returns one page of import batches, newest first. Editors and admins.
func (a *Admin) Imports(ctx context.Context, who auth.Identity, limit int, cursor string) ([]ImportBatch, string, error) {
	if _, _, err := a.staff(ctx, who, RoleEditor); err != nil {
		return nil, "", err
	}
	limit = pageLimit(limit, 20, 50)
	arg := db.ListImportBatchesParams{MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", errBadCursor
		}
		arg.BeforeCreatedAt, arg.BeforeID = &at, &id
	}
	rows, err := a.store.ListImportBatches(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list imports: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	out := make([]ImportBatch, 0, len(rows))
	for _, r := range rows {
		out = append(out, toImportBatch(r))
	}
	return out, next, nil
}

// Import returns a batch and one page of its rows in file order. kind is all, errors,
// duplicates or valid. Editors and admins.
func (a *Admin) Import(ctx context.Context, who auth.Identity, id uuid.UUID, kind string, limit int, cursor string) (ImportBatch, []ImportRowView, string, error) {
	if _, _, err := a.staff(ctx, who, RoleEditor); err != nil {
		return ImportBatch{}, nil, "", err
	}
	batch, err := a.importBatch(ctx, a.store, id)
	if err != nil {
		return ImportBatch{}, nil, "", err
	}
	if kind == "" {
		kind = "all"
	}
	limit = pageLimit(limit, 50, 100)
	arg := db.ListImportRowsParams{BatchID: id, Kind: kind, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 100
	if cursor != "" {
		after, err := strconv.ParseInt(cursor, 10, 32)
		if err != nil || after < 0 {
			return ImportBatch{}, nil, "", errBadCursor
		}
		arg.AfterRow = int32(after)
	}
	rows, err := a.store.ListImportRows(ctx, arg)
	if err != nil {
		return ImportBatch{}, nil, "", fmt.Errorf("list rows of import %s: %w", id, err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = strconv.Itoa(int(rows[len(rows)-1].RowNumber))
	}
	out := make([]ImportRowView, 0, len(rows))
	for _, r := range rows {
		var parsed storedRow
		if err := json.Unmarshal(r.Parsed, &parsed); err != nil {
			return ImportBatch{}, nil, "", fmt.Errorf("decode row %d of import %s: %w", r.RowNumber, id, err)
		}
		v := ImportRowView{Number: int(r.RowNumber), Status: RowValid, Question: parsed.ImportQuestion, Errors: []content.FieldError{},
			DuplicateOfRow: parsed.DuplicateOfRow, QuestionID: r.QuestionID}
		if err := json.Unmarshal(r.Errors, &v.Errors); err != nil {
			return ImportBatch{}, nil, "", fmt.Errorf("decode errors of row %d of import %s: %w", r.RowNumber, id, err)
		}
		if r.DuplicateOf != nil {
			v.DuplicateOf = &ImportDuplicate{ID: *r.DuplicateOf, StemExcerpt: content.Excerpt(deref(r.DuplicateStem), stemExcerptRunes), Status: deref(r.DuplicateStatus)}
			if r.DuplicateSimilarity != nil {
				v.DuplicateOf.Similarity = float64(*r.DuplicateSimilarity)
			}
		}
		switch {
		case len(v.Errors) > 0:
			v.Status = RowError
		case v.DuplicateOf != nil || v.DuplicateOfRow != nil:
			v.Status = RowDuplicate
		}
		out = append(out, v)
	}
	return batch, out, next, nil
}

// lockOwnBatch locks a batch for its creator or an admin.
func lockOwnBatch(ctx context.Context, q db.Querier, actor Profile, id uuid.UUID) (db.LockImportBatchRow, error) {
	b, err := q.LockImportBatch(ctx, id)
	if store.NotFound(err) {
		return b, NotFound("That import")
	}
	if err != nil {
		return b, fmt.Errorf("lock import %s: %w", id, err)
	}
	if !actor.HasRole(RoleAdmin) && (b.CreatedBy == nil || *b.CreatedBy != actor.ID) {
		return b, &Error{Code: CodeForbidden, Message: "Only the person who uploaded this file, or an admin, can do that."}
	}
	return b, nil
}

// passageKey identifies a passage by its subject and exact text, so the same passage arriving
// in several rows or several files is stored once.
func passageKey(subjectID uuid.UUID, body string) string {
	sum := sha256.Sum256([]byte(subjectID.String() + "\n" + body))
	return "import-passage:" + hex.EncodeToString(sum[:20])
}

// CommitImport turns every importable row of a previewed batch into a draft question, in one
// transaction. Committing a committed batch changes nothing. Its creator or an admin only.
func (a *Admin) CommitImport(ctx context.Context, who auth.Identity, id uuid.UUID, includeDuplicates bool) (ImportBatch, error) {
	actor, role, err := a.staff(ctx, who, RoleEditor)
	if err != nil {
		return ImportBatch{}, err
	}
	var out ImportBatch
	err = a.store.InTx(ctx, func(q db.Querier) error {
		b, err := lockOwnBatch(ctx, q, actor, id)
		if err != nil {
			return err
		}
		switch b.Status {
		case ImportCommitted:
			out, err = a.importBatch(ctx, q, id)
			return err
		case ImportPreview:
		default:
			return &Error{Code: CodeConflict, Message: "This import was discarded. Upload the file again."}
		}
		rows, err := q.ListImportableRows(ctx, db.ListImportableRowsParams{BatchID: id, IncludeDuplicates: includeDuplicates})
		if err != nil {
			return fmt.Errorf("list importable rows of %s: %w", id, err)
		}
		if len(rows) == 0 {
			return &Error{Code: CodeConflict, Message: "This import has no rows that can be imported."}
		}

		type questionRecord struct {
			ID          uuid.UUID  `json:"id"`
			SubjectID   uuid.UUID  `json:"subject_id"`
			TopicID     *uuid.UUID `json:"topic_id"`
			ExamID      *uuid.UUID `json:"exam_id"`
			Year        *int       `json:"year"`
			Stem        string     `json:"stem"`
			Lang        string     `json:"lang"`
			Dir         string     `json:"dir"`
			PassageID   *uuid.UUID `json:"passage_id"`
			Difficulty  int        `json:"difficulty"`
			Explanation string     `json:"explanation"`
			Source      string     `json:"source"`
			Licence     string     `json:"licence"`
			ExternalKey string     `json:"external_key"`
			StemNorm    string     `json:"stem_norm"`
			StemHash    string     `json:"stem_hash"`
		}
		type optionRecord struct {
			QuestionID uuid.UUID `json:"question_id"`
			Label      string    `json:"label"`
			Body       string    `json:"body"`
			IsCorrect  bool      `json:"is_correct"`
		}
		type linkRecord struct {
			RowNumber  int32     `json:"row_number"`
			QuestionID uuid.UUID `json:"question_id"`
		}
		questions := make([]questionRecord, 0, len(rows))
		var options []optionRecord
		links := make([]linkRecord, 0, len(rows))
		passages := map[string]uuid.UUID{}
		for _, r := range rows {
			var p storedRow
			if err := json.Unmarshal(r.Parsed, &p); err != nil {
				return fmt.Errorf("decode row %d of import %s: %w", r.RowNumber, id, err)
			}
			if p.SubjectID == nil {
				return fmt.Errorf("row %d of import %s has no errors and no subject", r.RowNumber, id)
			}
			norm := content.Normalise(p.Stem)
			rec := questionRecord{
				ID: uuid.New(), SubjectID: *p.SubjectID, TopicID: p.TopicID, ExamID: p.ExamID, Year: p.Year,
				Stem: p.Stem, Lang: p.Lang, Dir: p.Dir, Difficulty: p.Difficulty, Explanation: p.Explanation,
				Source: p.Source, Licence: p.Licence, ExternalKey: fmt.Sprintf("import:%s:%d", id, r.RowNumber),
				StemNorm: norm, StemHash: hex.EncodeToString(content.Hash(norm)),
			}
			if p.Passage != "" {
				key := passageKey(*p.SubjectID, p.Passage)
				passageID, ok := passages[key]
				if !ok {
					passageID, err = q.EnsureImportedPassage(ctx, db.EnsureImportedPassageParams{
						SubjectID: *p.SubjectID, Title: p.PassageTitle, Body: p.Passage, Lang: p.Lang, Dir: p.Dir,
						Source: p.Source, Licence: p.Licence, ExternalKey: &key,
					})
					if err != nil {
						return fmt.Errorf("save passage of row %d: %w", r.RowNumber, err)
					}
					passages[key] = passageID
				}
				rec.PassageID = &passageID
			}
			questions = append(questions, rec)
			for _, o := range p.Options {
				options = append(options, optionRecord{QuestionID: rec.ID, Label: o.Label, Body: o.Body, IsCorrect: o.Label == p.Answer})
			}
			links = append(links, linkRecord{RowNumber: r.RowNumber, QuestionID: rec.ID})
		}

		questionsJSON, err := json.Marshal(questions)
		if err != nil {
			return fmt.Errorf("encode imported questions: %w", err)
		}
		optionsJSON, err := json.Marshal(options)
		if err != nil {
			return fmt.Errorf("encode imported options: %w", err)
		}
		linksJSON, err := json.Marshal(links)
		if err != nil {
			return fmt.Errorf("encode imported rows: %w", err)
		}
		if _, err := q.InsertImportedQuestions(ctx, db.InsertImportedQuestionsParams{Rows: questionsJSON, CreatedBy: actor.ID}); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return &Error{Code: CodeConflict, Message: "The subjects or topics changed after this file was checked. Upload it again."}
			}
			return fmt.Errorf("insert imported questions: %w", err)
		}
		if err := q.InsertImportedOptions(ctx, optionsJSON); err != nil {
			return fmt.Errorf("insert imported options: %w", err)
		}
		if err := q.LinkImportRows(ctx, db.LinkImportRowsParams{BatchID: id, Rows: linksJSON}); err != nil {
			return fmt.Errorf("link imported rows: %w", err)
		}
		if err := q.SetImportBatchStatus(ctx, db.SetImportBatchStatusParams{ID: id, Status: ImportCommitted}); err != nil {
			return fmt.Errorf("mark import committed: %w", err)
		}
		if err := audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "import.commit", EntityType: "import", EntityID: id.String(),
			Before: map[string]any{"status": b.Status},
			After:  map[string]any{"status": ImportCommitted, "questions": len(questions), "includeDuplicates": includeDuplicates},
		}); err != nil {
			return err
		}
		out, err = a.importBatch(ctx, q, id)
		return err
	})
	return out, err
}

// DiscardImport throws a previewed batch away. Its creator or an admin only; a committed
// batch cannot be discarded.
func (a *Admin) DiscardImport(ctx context.Context, who auth.Identity, id uuid.UUID) (ImportBatch, error) {
	actor, role, err := a.staff(ctx, who, RoleEditor)
	if err != nil {
		return ImportBatch{}, err
	}
	var out ImportBatch
	err = a.store.InTx(ctx, func(q db.Querier) error {
		b, err := lockOwnBatch(ctx, q, actor, id)
		if err != nil {
			return err
		}
		switch b.Status {
		case ImportDiscarded:
		case ImportCommitted:
			return &Error{Code: CodeConflict, Message: "This import has been committed and cannot be discarded. Its questions are now drafts in the bank."}
		default:
			if err := q.SetImportBatchStatus(ctx, db.SetImportBatchStatusParams{ID: id, Status: ImportDiscarded}); err != nil {
				return fmt.Errorf("mark import discarded: %w", err)
			}
			if err := audit(ctx, q, auditEntry{
				Actor: &actor.ID, Role: role, Action: "import.discard", EntityType: "import", EntityID: id.String(),
				Before: map[string]any{"status": b.Status}, After: map[string]any{"status": ImportDiscarded},
			}); err != nil {
				return err
			}
		}
		out, err = a.importBatch(ctx, q, id)
		return err
	})
	return out, err
}
