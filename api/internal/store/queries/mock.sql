-- name: ListCompulsorySubjectSlugs :many
SELECT s.slug
FROM exam_subjects es
JOIN subjects s ON s.id = es.subject_id
WHERE es.exam_id = $1 AND es.is_listed AND es.is_compulsory
ORDER BY es.sort_order;

-- name: GetOpenMockForProfile :one
SELECT id, deadline_at FROM attempts
WHERE profile_id = $1 AND kind = 'mock' AND status = 'in_progress';

-- name: InsertMockAttempt :one
-- The deadline is fixed here, from the database clock, and never moved.
INSERT INTO attempts (profile_id, kind, is_timed, exam_id, snapshot, question_count, deadline_at, client_attempt_id)
VALUES (sqlc.arg('profile_id'), 'mock', true, sqlc.arg('exam_id'), sqlc.arg('snapshot'), sqlc.arg('question_count'),
        now() + make_interval(secs => sqlc.arg('duration_seconds')::int), sqlc.narg('client_attempt_id'))
RETURNING id;

-- name: InsertMockAttemptSubject :exec
INSERT INTO attempt_subjects (attempt_id, exam_subject_id, position, question_count) VALUES ($1, $2, $3, $4);

-- name: InsertMockAttemptAnswers :exec
INSERT INTO attempt_answers (attempt_id, question_id, exam_subject_id, position)
SELECT sqlc.arg('attempt_id'), u.question_id, sqlc.arg('exam_subject_id'), (u.position + sqlc.arg('position_offset')::int)::int
FROM unnest(sqlc.arg('question_ids')::uuid[]) WITH ORDINALITY AS u (question_id, position);

-- name: GetMockAttempt :one
SELECT id, profile_id, kind, snapshot, started_at, deadline_at, submitted_at, status,
       correct_count, score, max_score, time_used_seconds, now()::timestamptz AS server_time
FROM attempts WHERE id = $1;

-- name: LockMockAttempt :one
SELECT id, profile_id, kind, snapshot, started_at, deadline_at, submitted_at, status,
       correct_count, score, max_score, time_used_seconds, now()::timestamptz AS server_time
FROM attempts WHERE id = $1 FOR UPDATE;

-- name: ListMockAnswers :many
SELECT question_id, selected_option_id, version, time_spent_ms
FROM attempt_answers WHERE attempt_id = $1 ORDER BY position;

-- name: SaveMockAnswer :execrows
-- A save carrying a version no newer than the stored one changes nothing, so retried and
-- reordered requests are harmless.
UPDATE attempt_answers
SET selected_option_id = sqlc.narg('selected_option_id'), version = sqlc.arg('version'),
    time_spent_ms = greatest(time_spent_ms, sqlc.arg('time_spent_ms')),
    answered_at = CASE WHEN sqlc.narg('selected_option_id')::uuid IS NULL THEN NULL ELSE now() END
WHERE attempt_id = sqlc.arg('attempt_id') AND question_id = sqlc.arg('question_id') AND version < sqlc.arg('version');

-- name: MarkMockAnswers :exec
UPDATE attempt_answers aa
SET is_correct = (aa.question_id = ANY (sqlc.arg('correct_ids')::uuid[]))
WHERE aa.attempt_id = sqlc.arg('attempt_id');

-- name: SetMockSubjectScore :exec
UPDATE attempt_subjects SET correct_count = $3, score = $4, max_score = $5
WHERE attempt_id = $1 AND exam_subject_id = $2;

-- name: SubmitMockAttempt :execrows
UPDATE attempts
SET status = sqlc.arg('status'), submitted_at = sqlc.arg('submitted_at'), correct_count = sqlc.arg('correct_count'),
    score = sqlc.arg('score'), max_score = sqlc.arg('max_score'), time_used_seconds = sqlc.arg('time_used_seconds')
WHERE id = sqlc.arg('id') AND status = 'in_progress';

-- name: ListMockExams :many
SELECT a.id, a.status, a.question_count, a.started_at, a.deadline_at, a.submitted_at, a.correct_count,
       a.score, a.max_score, e.code AS exam_code,
       (a.snapshot ->> 'mode')::text AS mode,
       (SELECT array_agg(es.name ORDER BY s.position)::text[]
          FROM attempt_subjects s JOIN exam_subjects es ON es.id = s.exam_subject_id
         WHERE s.attempt_id = a.id) AS subject_names
FROM attempts a
JOIN exams e ON e.id = a.exam_id
WHERE a.profile_id = sqlc.arg('profile_id') AND a.kind = 'mock'
  AND (sqlc.narg('before_started_at')::timestamptz IS NULL
       OR (a.started_at, a.id) < (sqlc.narg('before_started_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY a.started_at DESC, a.id DESC
LIMIT sqlc.arg('max_rows');

-- name: ListOverdueMockIDs :many
SELECT id FROM attempts
WHERE kind = 'mock' AND status = 'in_progress' AND deadline_at < now() - make_interval(secs => sqlc.arg('grace_seconds')::int)
ORDER BY deadline_at
LIMIT sqlc.arg('max_rows');
