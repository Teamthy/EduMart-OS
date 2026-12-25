-- name: HasToppedUp :one
-- Offline practice is for students who have paid at least once.
SELECT EXISTS (SELECT 1 FROM payments WHERE profile_id = sqlc.arg('profile_id')::uuid AND status = 'succeeded');

-- name: ListDownloadOptions :many
-- What the student's own subjects offer: each subject whole, then each past-paper year. One who
-- has not chosen subjects is offered every subject of their exam, as on the home screen. The
-- size is worked out from the text and pictures, so it is close but not exact.
WITH q AS (
  SELECT es.id AS exam_subject_id, e.code AS exam_code, s.slug AS subject_slug, es.name AS subject_name, es.sort_order, q.year,
         length(q.stem) + length(q.explanation) + 900
           + coalesce((SELECT sum(octet_length(o.body)) FROM options o WHERE o.question_id = q.id), 0)
           + coalesce((SELECT m.byte_size * 4 / 3 FROM media_assets m WHERE m.id = q.media_id), 0) AS bytes
  FROM profiles p
  JOIN exam_subjects es ON CASE
    WHEN EXISTS (SELECT 1 FROM profile_subjects ps WHERE ps.profile_id = p.id)
      THEN EXISTS (SELECT 1 FROM profile_subjects ps WHERE ps.profile_id = p.id AND ps.exam_subject_id = es.id)
    ELSE es.exam_id = p.target_exam_id END
  JOIN exams e ON e.id = es.exam_id
  JOIN subjects s ON s.id = es.subject_id
  JOIN questions q ON q.subject_id = s.id AND q.status = 'published' AND q.type = 'objective'
    AND (q.exam_id IS NULL OR q.exam_id = es.exam_id)
  WHERE p.id = sqlc.arg('profile_id')::uuid AND es.is_listed AND e.is_active
)
SELECT exam_code, subject_slug, subject_name, year, count(*)::int AS question_count, sum(bytes)::bigint AS estimated_bytes
FROM q
GROUP BY GROUPING SETS ((exam_subject_id, exam_code, subject_slug, subject_name, sort_order), (exam_subject_id, exam_code, subject_slug, subject_name, sort_order, year))
HAVING GROUPING(year) = 1 OR year IS NOT NULL
ORDER BY sort_order, subject_name, exam_code, GROUPING(year) DESC, year DESC;

-- name: InsertDownload :exec
INSERT INTO downloads (id, profile_id, attempt_id, exam_subject_id, year, question_count, byte_size, content_etag, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now() + make_interval(days => sqlc.arg('days')::int));

-- name: ListDownloads :many
SELECT d.id, d.year, d.question_count, d.byte_size, d.expires_at, d.created_at, a.status,
       e.code AS exam_code, s.slug AS subject_slug, es.name AS subject_name
FROM downloads d
JOIN attempts a ON a.id = d.attempt_id
JOIN exam_subjects es ON es.id = d.exam_subject_id
JOIN exams e ON e.id = es.exam_id
JOIN subjects s ON s.id = es.subject_id
WHERE d.profile_id = sqlc.arg('profile_id') AND d.revoked_at IS NULL AND d.expires_at > now()
ORDER BY d.created_at DESC, d.id
LIMIT sqlc.arg('max_rows');

-- name: GetDownload :one
-- Someone else's download reads as missing. Expiry is judged by the caller, because results
-- are still taken for a set that has expired but its questions are not sent again.
SELECT d.id, d.attempt_id, d.year, d.question_count, d.byte_size, d.expires_at, d.created_at,
       (d.revoked_at IS NULL AND d.expires_at > now())::bool AS is_live
FROM downloads d WHERE d.id = sqlc.arg('id') AND d.profile_id = sqlc.arg('profile_id');

-- name: GetDownloadByAttempt :one
SELECT id FROM downloads WHERE attempt_id = $1;

-- name: RecordOfflineAnswer :execrows
-- As RecordPracticeAnswer, dated when the student answered. The first answer stands.
UPDATE attempt_answers
SET selected_option_id = sqlc.arg('option_id')::uuid, is_correct = sqlc.arg('is_correct')::bool,
    time_spent_ms = sqlc.arg('time_spent_ms'), version = version + 1, answered_at = sqlc.arg('answered_at')::timestamptz
WHERE attempt_id = sqlc.arg('attempt_id') AND question_id = sqlc.arg('question_id') AND answered_at IS NULL;

-- name: AddAnsweredOn :exec
-- Answers given without a connection count for the day they were given, so practising offline
-- keeps a streak.
INSERT INTO daily_usage (profile_id, day, questions_served, questions_answered)
VALUES (sqlc.arg('profile_id')::uuid, (sqlc.arg('day')::text)::date, 0, sqlc.arg('answered'))
ON CONFLICT (profile_id, day) WHERE profile_id IS NOT NULL DO UPDATE
SET questions_answered = daily_usage.questions_answered + excluded.questions_answered;
