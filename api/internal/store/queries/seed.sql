-- name: UpsertExam :one
INSERT INTO exams (code, name, body, sort_order)
VALUES ($1, $2, $3, $4)
ON CONFLICT (code) DO UPDATE SET name = excluded.name, body = excluded.body, sort_order = excluded.sort_order
RETURNING id;

-- name: UpsertSubject :one
INSERT INTO subjects (slug, name, group_code, lang, dir)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (slug) DO UPDATE SET name = excluded.name, group_code = excluded.group_code,
  lang = excluded.lang, dir = excluded.dir
RETURNING id;

-- name: UpsertExamSubject :one
INSERT INTO exam_subjects (exam_id, subject_id, name, is_compulsory, sort_order)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (exam_id, subject_id) DO UPDATE SET name = excluded.name,
  is_compulsory = excluded.is_compulsory, sort_order = excluded.sort_order
RETURNING id;

-- name: UpsertTopic :one
INSERT INTO topics (subject_id, slug, name, sort_order)
VALUES ($1, $2, $3, $4)
ON CONFLICT (subject_id, slug) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order
RETURNING id;

-- name: LinkTopicToExamSubjects :exec
-- Until the syllabuses are confirmed, a seeded topic counts for every exam its subject is in.
INSERT INTO exam_subject_topics (exam_subject_id, topic_id)
SELECT es.id, sqlc.arg('topic_id')
FROM exam_subjects es
WHERE es.subject_id = sqlc.arg('subject_id')
ON CONFLICT DO NOTHING;

-- name: SeedExamConfig :exec
-- Inserts version 1 only. A format an admin has since changed is never overwritten by the seed.
INSERT INTO exam_configs (exam_id, exam_subject_id, version, question_count, duration_seconds,
                          duration_scope, scoring, verification, notes)
VALUES ($1, $2, 1, $3, $4, $5, $6, 'unverified', $7)
ON CONFLICT DO NOTHING;

-- name: UpsertPassage :one
INSERT INTO passages (subject_id, title, body, lang, dir, source, licence, external_key)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (external_key) DO UPDATE SET title = excluded.title, body = excluded.body,
  lang = excluded.lang, dir = excluded.dir
RETURNING id;

-- name: UpsertSampleQuestion :one
INSERT INTO questions (subject_id, topic_id, stem, lang, dir, passage_id, difficulty, explanation,
                       status, source, licence, is_sample, external_key, stem_norm, stem_hash, published_at, media_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'published', $9, $10, true, $11, $12, $13, now(), $14)
ON CONFLICT (external_key) DO UPDATE SET topic_id = excluded.topic_id, stem = excluded.stem,
  lang = excluded.lang, dir = excluded.dir, passage_id = excluded.passage_id,
  difficulty = excluded.difficulty, explanation = excluded.explanation,
  stem_norm = excluded.stem_norm, stem_hash = excluded.stem_hash, media_id = excluded.media_id
RETURNING id;

-- name: ClearCorrectOption :exec
-- Run before re-seeding a question's options so the one-correct-option index never sees two.
UPDATE options SET is_correct = false WHERE question_id = $1;

-- name: UpsertOption :exec
-- Options are updated in place: a student's saved answer points at the option row.
INSERT INTO options (question_id, label, body, lang, dir, is_correct)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (question_id, label) DO UPDATE
SET body = excluded.body, lang = excluded.lang, dir = excluded.dir, is_correct = excluded.is_correct;

-- name: UpsertMediaAsset :one
INSERT INTO media_assets (kind, storage_path, content_type, byte_size, sha256, width, height, alt_text)
VALUES ('image', $1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (storage_path) DO UPDATE
SET content_type = excluded.content_type, byte_size = excluded.byte_size, sha256 = excluded.sha256,
    width = excluded.width, height = excluded.height, alt_text = excluded.alt_text
RETURNING id;

-- name: CountSampleQuestions :one
SELECT count(*)::int FROM questions WHERE is_sample;
