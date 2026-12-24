-- Students report a problem with a question; reviewers answer. The student sees the answer.

-- name: StudentWasServedQuestion :one
-- Whether the question was ever put in front of this student, in practice or in a mock exam.
SELECT EXISTS (
  SELECT 1 FROM attempt_answers aa
  JOIN attempts a ON a.id = aa.attempt_id
  WHERE aa.question_id = sqlc.arg('question_id')::uuid AND a.profile_id = sqlc.arg('profile_id')::uuid
);

-- name: LockProfileForReport :exec
-- Serialises one student's reports, so two taps cannot both pass the checks below.
SELECT 1 FROM profiles WHERE id = $1 FOR UPDATE;

-- name: GetOpenReportByReporter :one
SELECT id FROM question_reports
WHERE reporter_id = sqlc.arg('reporter_id')::uuid AND question_id = sqlc.arg('question_id')::uuid AND status = 'open'
ORDER BY created_at
LIMIT 1;

-- name: CountOpenReportsByReporter :one
SELECT count(*)::int FROM question_reports WHERE reporter_id = sqlc.arg('reporter_id')::uuid AND status = 'open';

-- name: InsertQuestionReport :one
INSERT INTO question_reports (question_id, reporter_id, reason, note)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: GetQuestionReport :one
SELECT r.id, r.question_id, r.reporter_id, r.reason, r.note, r.status, r.resolution, r.resolved_at, r.created_at,
       left(q.stem, 160)::text AS question_excerpt, q.status AS question_status, q.lang AS question_lang, q.dir AS question_dir,
       s.name AS subject_name, rp.first_name AS reporter_name, rs.first_name AS resolver_name,
       (SELECT count(*) FROM question_reports o WHERE o.question_id = r.question_id AND o.status = 'open')::int AS open_for_question
FROM question_reports r
JOIN questions q ON q.id = r.question_id
JOIN subjects s ON s.id = q.subject_id
LEFT JOIN profiles rp ON rp.id = r.reporter_id
LEFT JOIN profiles rs ON rs.id = r.resolved_by
WHERE r.id = $1;

-- name: LockQuestionReport :one
SELECT id, question_id, reporter_id, reason, note, status FROM question_reports WHERE id = $1 FOR UPDATE;

-- name: ListReportsByReporter :many
-- A student's own reports, newest first.
SELECT r.id, r.question_id, r.reporter_id, r.reason, r.note, r.status, r.resolution, r.resolved_at, r.created_at,
       left(q.stem, 160)::text AS question_excerpt, q.status AS question_status, q.lang AS question_lang, q.dir AS question_dir,
       s.name AS subject_name
FROM question_reports r
JOIN questions q ON q.id = r.question_id
JOIN subjects s ON s.id = q.subject_id
WHERE r.reporter_id = sqlc.arg('reporter_id')::uuid
ORDER BY r.created_at DESC, r.id DESC
LIMIT sqlc.arg('max_rows');

-- name: AdminListReports :many
-- The reviewers' queue: open reports oldest first, answered ones newest first.
SELECT r.id, r.question_id, r.reporter_id, r.reason, r.note, r.status, r.resolution, r.resolved_at, r.created_at,
       left(q.stem, 160)::text AS question_excerpt, q.status AS question_status, q.lang AS question_lang, q.dir AS question_dir,
       s.name AS subject_name, rp.first_name AS reporter_name, rs.first_name AS resolver_name,
       (SELECT count(*) FROM question_reports o WHERE o.question_id = r.question_id AND o.status = 'open')::int AS open_for_question
FROM question_reports r
JOIN questions q ON q.id = r.question_id
JOIN subjects s ON s.id = q.subject_id
LEFT JOIN profiles rp ON rp.id = r.reporter_id
LEFT JOIN profiles rs ON rs.id = r.resolved_by
WHERE r.status = sqlc.arg('status')::text
  AND (sqlc.narg('question_id')::uuid IS NULL OR r.question_id = sqlc.narg('question_id')::uuid)
  AND (sqlc.narg('cursor_at')::timestamptz IS NULL
       OR (sqlc.arg('status')::text = 'open' AND (r.created_at, r.id) > (sqlc.narg('cursor_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
       OR (sqlc.arg('status')::text <> 'open' AND (r.created_at, r.id) < (sqlc.narg('cursor_at')::timestamptz, sqlc.narg('cursor_id')::uuid)))
ORDER BY CASE WHEN sqlc.arg('status')::text = 'open' THEN r.created_at END ASC,
         CASE WHEN sqlc.arg('status')::text = 'open' THEN r.id END ASC,
         r.created_at DESC, r.id DESC
LIMIT sqlc.arg('max_rows');

-- name: ResolveQuestionReport :execrows
UPDATE question_reports
SET status = sqlc.arg('status'), resolution = sqlc.arg('resolution'), resolved_by = sqlc.arg('resolved_by'), resolved_at = now()
WHERE id = sqlc.arg('id') AND status = 'open';

-- name: CountOpenReports :one
SELECT count(*)::int FROM question_reports WHERE status = 'open';
