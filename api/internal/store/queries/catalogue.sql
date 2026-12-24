-- name: ListActiveExams :many
SELECT id, code, name, body
FROM exams
WHERE is_active
ORDER BY sort_order, name;

-- name: GetActiveExamByCode :one
SELECT id, code, name, body
FROM exams
WHERE code = $1 AND is_active;

-- name: ListExamSubjects :many
SELECT es.id, s.slug, es.name, s.group_code, es.is_compulsory, s.lang, s.dir,
       (SELECT count(*) FROM questions q
         WHERE q.subject_id = s.id AND q.status = 'published')::int AS published_questions
FROM exam_subjects es
JOIN subjects s ON s.id = es.subject_id
WHERE es.exam_id = $1 AND es.is_listed
ORDER BY es.sort_order, es.name;

-- name: GetExamSubjectBySlug :one
SELECT es.id, s.id AS subject_id, s.slug, es.name, s.group_code, es.is_compulsory, s.lang, s.dir,
       (SELECT count(*) FROM questions q
         WHERE q.subject_id = s.id AND q.status = 'published')::int AS published_questions
FROM exam_subjects es
JOIN subjects s ON s.id = es.subject_id
WHERE es.exam_id = $1 AND s.slug = $2 AND es.is_listed;

-- name: ListTopicsForExamSubject :many
SELECT t.id, t.slug, t.name,
       (SELECT count(*) FROM questions q
         WHERE q.topic_id = t.id AND q.status = 'published')::int AS published_questions
FROM exam_subject_topics est
JOIN topics t ON t.id = est.topic_id
WHERE est.exam_subject_id = $1
ORDER BY t.sort_order, t.name;

-- name: GetActiveExamConfig :one
-- The subject's own format if it has one, otherwise the exam-wide default.
SELECT id, version, question_count, duration_seconds, duration_scope, scoring, verification
FROM exam_configs
WHERE exam_id = $1
  AND is_active
  AND (exam_subject_id = sqlc.narg('exam_subject_id')::uuid OR exam_subject_id IS NULL)
ORDER BY exam_subject_id NULLS LAST
LIMIT 1;

-- name: CountListedExamSubjects :one
SELECT count(*)::int
FROM exam_subjects
WHERE id = ANY(sqlc.arg('ids')::uuid[]) AND is_listed;

-- name: ListPaperYears :many
-- The years this subject has published past-paper questions for, newest first. The filter
-- matches PickBankQuestionIDs, so a year listed here always has that many to practise.
SELECT q.year::int AS year, count(*)::int AS published_questions
FROM questions q
WHERE q.subject_id = sqlc.arg('subject_id')
  AND q.status = 'published' AND q.type = 'objective' AND q.year IS NOT NULL
  AND (q.exam_id IS NULL OR q.exam_id = sqlc.arg('exam_id'))
GROUP BY q.year
ORDER BY q.year DESC;
