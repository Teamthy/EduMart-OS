-- Staff tooling. Every query here is reached only through service.Admin, which checks the
-- caller's role first.

-- name: InsertAuditEntry :exec
-- The audit log is append-only: this insert and the list below are the only queries for it.
INSERT INTO audit_log (actor_id, actor_role, action, entity_type, entity_id, before, after, request_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListAuditLog :many
SELECT a.id, a.actor_id, p.first_name AS actor_name, a.actor_role, a.action, a.entity_type, a.entity_id,
       a.before, a.after, a.request_id, a.created_at
FROM audit_log a
LEFT JOIN profiles p ON p.id = a.actor_id
WHERE (sqlc.narg('entity_type')::text IS NULL OR a.entity_type = sqlc.narg('entity_type')::text)
  AND (sqlc.narg('entity_id')::text IS NULL OR a.entity_id = sqlc.narg('entity_id')::text)
  AND (sqlc.narg('actor_id')::uuid IS NULL OR a.actor_id = sqlc.narg('actor_id')::uuid)
  AND (sqlc.narg('before_id')::bigint IS NULL OR a.id < sqlc.narg('before_id')::bigint)
ORDER BY a.id DESC
LIMIT sqlc.arg('max_rows');

-- name: GetLatestSendBack :one
-- Why a draft was sent back from review, for the person who has to fix it. Only when being
-- sent back is the last thing that happened to it: a retired question brought back to draft
-- does not show a note from an earlier life.
SELECT t.note, t.by_name, t.created_at
FROM (
  SELECT coalesce(a.after ->> 'note', '')::text AS note, p.first_name AS by_name, a.created_at,
         a.before ->> 'status' AS was
  FROM audit_log a
  LEFT JOIN profiles p ON p.id = a.actor_id
  WHERE a.entity_type = 'question' AND a.entity_id = sqlc.arg('question_id')::text
    AND a.action = 'question.transition'
  ORDER BY a.id DESC
  LIMIT 1
) t
WHERE t.was = 'in_review';

-- name: RevokeRole :execrows
DELETE FROM roles WHERE profile_id = $1 AND role = $2;

-- name: LockAdminIDs :many
-- Taken before any change to roles, so two admins cannot remove each other at the same time.
SELECT profile_id FROM roles WHERE role = 'admin' ORDER BY profile_id FOR UPDATE;

-- name: GetProfileName :one
SELECT first_name FROM profiles WHERE id = $1;

-- name: ListStaff :many
SELECT p.id, p.first_name, array_agg(r.role ORDER BY r.role)::text[] AS roles,
       max(r.created_at)::timestamptz AS granted_at
FROM roles r
JOIN profiles p ON p.id = r.profile_id
GROUP BY p.id, p.first_name
ORDER BY p.first_name, p.id;

-- name: ListSubjectsBySlugs :many
SELECT id, slug, name, lang, dir FROM subjects WHERE slug = ANY (sqlc.arg('slugs')::text[]);

-- name: ListTopicsForSubjects :many
SELECT id, subject_id, slug, name FROM topics WHERE subject_id = ANY (sqlc.arg('subject_ids')::uuid[]);

-- name: ListExamSubjectPairs :many
-- Which exams offer which subjects, for checking a question's exam against its subject.
SELECT e.id AS exam_id, e.code AS exam_code, es.subject_id
FROM exam_subjects es
JOIN exams e ON e.id = es.exam_id
WHERE es.subject_id = ANY (sqlc.arg('subject_ids')::uuid[]);

-- name: GetPassageSubject :one
SELECT subject_id FROM passages WHERE id = $1;

-- name: EnsureImportedPassage :one
-- The same passage text in the same subject is stored once, however many imports carry it.
-- The no-op update is there so the existing row's id is returned.
INSERT INTO passages (subject_id, title, body, lang, dir, source, licence, external_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (external_key) DO UPDATE SET external_key = excluded.external_key
RETURNING id;

-- name: AdminListQuestions :many
SELECT q.id, q.status, q.type, q.stem, q.year, q.is_sample, q.updated_at, q.topic_id,
       s.slug AS subject_slug, s.name AS subject_name, t.name AS topic_name, e.code AS exam_code,
       p.first_name AS created_by_name
FROM questions q
JOIN subjects s ON s.id = q.subject_id
LEFT JOIN topics t ON t.id = q.topic_id
LEFT JOIN exams e ON e.id = q.exam_id
LEFT JOIN profiles p ON p.id = q.created_by
WHERE (sqlc.narg('status')::text IS NULL OR q.status = sqlc.narg('status')::text)
  AND (sqlc.narg('subject_slug')::text IS NULL OR s.slug = sqlc.narg('subject_slug')::text)
  AND (sqlc.narg('topic_id')::uuid IS NULL OR q.topic_id = sqlc.narg('topic_id')::uuid)
  AND (sqlc.narg('exam_code')::text IS NULL OR e.code = sqlc.narg('exam_code')::text)
  AND (sqlc.narg('year')::int IS NULL OR q.year = sqlc.narg('year')::int)
  AND (sqlc.narg('created_by')::uuid IS NULL OR q.created_by = sqlc.narg('created_by')::uuid)
  AND (sqlc.narg('search')::text IS NULL OR q.stem_norm LIKE '%' || sqlc.narg('search')::text || '%')
  AND (sqlc.narg('before_updated_at')::timestamptz IS NULL
       OR (q.updated_at, q.id) < (sqlc.narg('before_updated_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY q.updated_at DESC, q.id DESC
LIMIT sqlc.arg('max_rows');

-- name: AdminGetQuestion :one
-- The staff view: everything, the answer key included. Never used to answer a student.
SELECT q.id, q.status, q.type, q.stem, q.lang, q.dir, q.year, q.difficulty, q.explanation, q.source,
       q.licence, q.is_sample, q.created_at, q.updated_at, q.published_at,
       q.subject_id, s.slug AS subject_slug, s.name AS subject_name,
       q.topic_id, t.name AS topic_name, e.code AS exam_code,
       q.created_by, cp.first_name AS created_by_name,
       q.reviewed_by, rp.first_name AS reviewed_by_name,
       q.passage_id, pa.title AS passage_title, pa.body AS passage_body, pa.lang AS passage_lang, pa.dir AS passage_dir
FROM questions q
JOIN subjects s ON s.id = q.subject_id
LEFT JOIN topics t ON t.id = q.topic_id
LEFT JOIN exams e ON e.id = q.exam_id
LEFT JOIN profiles cp ON cp.id = q.created_by
LEFT JOIN profiles rp ON rp.id = q.reviewed_by
LEFT JOIN passages pa ON pa.id = q.passage_id
WHERE q.id = $1;

-- name: LockQuestion :one
-- Every change to a question starts here, so two edits or transitions cannot interleave.
SELECT q.id, q.subject_id, s.slug AS subject_slug, q.topic_id, q.exam_id, q.year, q.type, q.stem, q.lang, q.dir,
       q.passage_id, q.difficulty, q.explanation, q.status, q.source, q.licence, q.created_by, q.reviewed_by,
       q.published_at
FROM questions q
JOIN subjects s ON s.id = q.subject_id
WHERE q.id = $1
FOR UPDATE OF q;

-- name: InsertQuestion :one
INSERT INTO questions (subject_id, topic_id, exam_id, year, type, stem, lang, dir, passage_id, difficulty,
                       explanation, status, source, licence, is_sample, stem_norm, stem_hash, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'draft', $12, $13, false, $14, $15, $16)
RETURNING id;

-- name: UpdateQuestion :exec
UPDATE questions
SET subject_id = $2, topic_id = $3, exam_id = $4, year = $5, stem = $6, lang = $7, dir = $8, passage_id = $9,
    difficulty = $10, explanation = $11, source = $12, licence = $13, stem_norm = $14, stem_hash = $15
WHERE id = $1;

-- name: DeleteOptionsNotIn :exec
-- Fails with a foreign key violation if a student's answer points at one of them.
DELETE FROM options WHERE question_id = sqlc.arg('question_id') AND NOT (label = ANY (sqlc.arg('labels')::text[]));

-- name: SetQuestionStatus :exec
UPDATE questions
SET status = sqlc.arg('status'),
    reviewed_by = CASE WHEN sqlc.arg('status') = 'published' THEN sqlc.narg('reviewed_by')::uuid ELSE reviewed_by END,
    published_at = CASE WHEN sqlc.arg('status') = 'published' THEN now() ELSE published_at END
WHERE id = sqlc.arg('id');

-- name: InsertQuestionRevision :exec
INSERT INTO question_revisions (question_id, snapshot, changed_by) VALUES ($1, $2, $3);

-- name: ListQuestionRevisions :many
SELECT r.id, p.first_name AS changed_by_name, r.created_at
FROM question_revisions r
LEFT JOIN profiles p ON p.id = r.changed_by
WHERE r.question_id = $1
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg('max_rows');

-- name: FindDuplicateQuestions :many
-- Same normalised stem, or one at least as similar as the threshold, in the same subject. The
-- % operator lets the trigram index narrow the search before similarity() is compared.
SELECT q.id, q.status, q.stem, similarity(q.stem_norm, sqlc.arg('stem_norm')::text)::real AS similarity
FROM questions q
WHERE q.subject_id = sqlc.arg('subject_id')
  AND (sqlc.narg('exclude_id')::uuid IS NULL OR q.id <> sqlc.narg('exclude_id')::uuid)
  AND (q.stem_hash = sqlc.arg('stem_hash')::bytea
       OR (q.stem_norm % sqlc.arg('stem_norm')::text
           AND similarity(q.stem_norm, sqlc.arg('stem_norm')::text) >= sqlc.arg('threshold')::real))
ORDER BY similarity DESC, q.id
LIMIT sqlc.arg('max_rows');

-- name: FindImportDuplicates :many
-- The closest existing question for each row of an import, in one query. `rows` is a JSON
-- array of {n, subject_id, norm, hash (hex)}.
SELECT r.n::int AS row_number, d.id, d.similarity
FROM jsonb_to_recordset(sqlc.arg('rows')::jsonb) AS r (n int, subject_id uuid, norm text, hash text)
CROSS JOIN LATERAL (
  SELECT q.id, similarity(q.stem_norm, r.norm)::real AS similarity
  FROM questions q
  WHERE q.subject_id = r.subject_id
    AND (q.stem_hash = decode(r.hash, 'hex')
         OR (q.stem_norm % r.norm AND similarity(q.stem_norm, r.norm) >= sqlc.arg('threshold')::real))
  ORDER BY similarity DESC, q.id
  LIMIT 1
) d;

-- name: AdminQuestionCounts :many
SELECT status, count(*)::int AS total FROM questions GROUP BY status;

-- name: CountReviewQueue :one
-- Questions in review that this person may publish: not their own, unless they are an admin.
SELECT count(*)::int
FROM questions
WHERE status = 'in_review'
  AND (sqlc.arg('include_own')::boolean OR created_by IS DISTINCT FROM sqlc.arg('profile_id')::uuid);

-- name: AdminCoverage :many
-- For every listed subject of every active exam: how many published objective questions a mock
-- can draw on, against the number the exam's format asks for.
SELECT e.code AS exam_code, s.slug AS subject_slug, es.name AS subject_name,
       coalesce(pq.total, 0)::int AS published_questions,
       coalesce(cfg.question_count, 0)::int AS format_question_count
FROM exam_subjects es
JOIN exams e ON e.id = es.exam_id AND e.is_active
JOIN subjects s ON s.id = es.subject_id
LEFT JOIN LATERAL (
  SELECT count(*) AS total
  FROM questions q
  WHERE q.subject_id = es.subject_id AND q.status = 'published' AND q.type = 'objective'
    AND (q.exam_id IS NULL OR q.exam_id = es.exam_id)
) pq ON true
LEFT JOIN LATERAL (
  SELECT c.question_count
  FROM exam_configs c
  WHERE c.exam_id = es.exam_id AND c.is_active
    AND (c.exam_subject_id = es.id OR c.exam_subject_id IS NULL)
  ORDER BY c.exam_subject_id NULLS LAST
  LIMIT 1
) cfg ON true
WHERE es.is_listed
ORDER BY e.sort_order, es.sort_order, es.name;

-- name: InsertImportBatch :one
INSERT INTO import_batches (created_by, filename, format, status, total_rows, valid_rows, error_rows, duplicate_rows)
VALUES ($1, $2, $3, 'preview', $4, $5, $6, $7)
RETURNING id;

-- name: InsertImportRows :exec
-- All the rows of a batch in one statement. `rows` is a JSON array of
-- {row_number, raw, parsed, errors, duplicate_of, duplicate_similarity}.
INSERT INTO import_rows (batch_id, row_number, raw, parsed, errors, duplicate_of, duplicate_similarity)
SELECT sqlc.arg('batch_id')::uuid, r.row_number, r.raw, r.parsed, r.errors, r.duplicate_of, r.duplicate_similarity
FROM jsonb_to_recordset(sqlc.arg('rows')::jsonb)
  AS r (row_number int, raw jsonb, parsed jsonb, errors jsonb, duplicate_of uuid, duplicate_similarity real);

-- name: GetImportBatch :one
SELECT b.id, b.created_by, p.first_name AS created_by_name, b.filename, b.format, b.status,
       b.total_rows, b.valid_rows, b.error_rows, b.duplicate_rows, b.created_at, b.updated_at,
       (SELECT count(*) FROM import_rows r WHERE r.batch_id = b.id AND r.question_id IS NOT NULL)::int AS imported_rows
FROM import_batches b
LEFT JOIN profiles p ON p.id = b.created_by
WHERE b.id = $1;

-- name: LockImportBatch :one
SELECT id, created_by, status FROM import_batches WHERE id = $1 FOR UPDATE;

-- name: ListImportBatches :many
SELECT b.id, b.created_by, p.first_name AS created_by_name, b.filename, b.format, b.status,
       b.total_rows, b.valid_rows, b.error_rows, b.duplicate_rows, b.created_at, b.updated_at,
       (SELECT count(*) FROM import_rows r WHERE r.batch_id = b.id AND r.question_id IS NOT NULL)::int AS imported_rows
FROM import_batches b
LEFT JOIN profiles p ON p.id = b.created_by
WHERE (sqlc.narg('before_created_at')::timestamptz IS NULL
       OR (b.created_at, b.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY b.created_at DESC, b.id DESC
LIMIT sqlc.arg('max_rows');

-- name: ListImportRows :many
-- kind is all, errors, duplicates or valid. A row with errors is never counted as a duplicate.
SELECT r.row_number, r.parsed, r.errors, r.duplicate_of, r.duplicate_similarity, r.question_id,
       d.stem AS duplicate_stem, d.status AS duplicate_status
FROM import_rows r
LEFT JOIN questions d ON d.id = r.duplicate_of
WHERE r.batch_id = sqlc.arg('batch_id')
  AND r.row_number > sqlc.arg('after_row')
  AND CASE sqlc.arg('kind')::text
        WHEN 'errors' THEN r.errors <> '[]'::jsonb
        WHEN 'duplicates' THEN r.errors = '[]'::jsonb AND (r.duplicate_of IS NOT NULL OR r.parsed ? 'duplicateOfRow')
        WHEN 'valid' THEN r.errors = '[]'::jsonb AND r.duplicate_of IS NULL AND NOT (r.parsed ? 'duplicateOfRow')
        ELSE true
      END
ORDER BY r.row_number
LIMIT sqlc.arg('max_rows');

-- name: ListImportableRows :many
-- The rows a commit turns into questions: no errors, and no duplicates unless asked for.
SELECT r.row_number, r.parsed
FROM import_rows r
WHERE r.batch_id = sqlc.arg('batch_id') AND r.errors = '[]'::jsonb AND r.question_id IS NULL
  AND (sqlc.arg('include_duplicates')::boolean
       OR (r.duplicate_of IS NULL AND NOT (r.parsed ? 'duplicateOfRow')))
ORDER BY r.row_number;

-- name: InsertImportedQuestions :execrows
-- Drafts for a whole import in one statement. `rows` is a JSON array; ids are chosen by the
-- service so the options can point at them. external_key makes a repeat impossible.
INSERT INTO questions (id, subject_id, topic_id, exam_id, year, type, stem, lang, dir, passage_id, difficulty,
                       explanation, status, source, licence, is_sample, external_key, stem_norm, stem_hash, created_by)
SELECT r.id, r.subject_id, r.topic_id, r.exam_id, r.year, 'objective', r.stem, r.lang, r.dir, r.passage_id, r.difficulty,
       r.explanation, 'draft', r.source, r.licence, false, r.external_key, r.stem_norm, decode(r.stem_hash, 'hex'),
       sqlc.arg('created_by')::uuid
FROM jsonb_to_recordset(sqlc.arg('rows')::jsonb)
  AS r (id uuid, subject_id uuid, topic_id uuid, exam_id uuid, year int, stem text, lang text, dir text,
        passage_id uuid, difficulty smallint, explanation text, source text, licence text, external_key text,
        stem_norm text, stem_hash text);

-- name: InsertImportedOptions :exec
INSERT INTO options (question_id, label, body, is_correct)
SELECT r.question_id, r.label, r.body, r.is_correct
FROM jsonb_to_recordset(sqlc.arg('rows')::jsonb) AS r (question_id uuid, label text, body text, is_correct boolean);

-- name: LinkImportRows :exec
UPDATE import_rows r
SET question_id = u.question_id
FROM jsonb_to_recordset(sqlc.arg('rows')::jsonb) AS u (row_number int, question_id uuid)
WHERE r.batch_id = sqlc.arg('batch_id') AND r.row_number = u.row_number;

-- name: SetImportBatchStatus :exec
UPDATE import_batches SET status = $2 WHERE id = $1;
