-- name: CreateGuestSession :one
INSERT INTO guest_sessions (token_hash, expires_at) VALUES ($1, $2) RETURNING id;

-- name: GetGuestSessionByTokenHash :one
SELECT id, claimed_by, expires_at FROM guest_sessions WHERE token_hash = $1;

-- name: LockGuestSessionByTokenHash :one
SELECT id, claimed_by, expires_at FROM guest_sessions WHERE token_hash = $1 FOR UPDATE;

-- name: CountAttemptsForGuest :one
SELECT count(*)::int FROM attempts WHERE guest_session_id = $1;

-- name: MarkGuestSessionClaimed :exec
UPDATE guest_sessions SET claimed_by = $2, claimed_at = now() WHERE id = $1;

-- name: ListGuestAttemptIDs :many
SELECT id FROM attempts WHERE guest_session_id = $1 ORDER BY started_at;

-- name: ReassignGuestAttempts :exec
UPDATE attempts SET profile_id = $2, guest_session_id = NULL WHERE guest_session_id = $1;

-- name: PickBankQuestionIDs :many
-- Published objective questions for a subject, least-seen by this student first, then random.
-- What the student has seen is gathered once from their own attempts. MATERIALIZED keeps it
-- that way: counted per question instead, one draw costs a lookup for every question in the bank.
WITH seen AS MATERIALIZED (
  SELECT aa.question_id, count(*) AS times
  FROM attempts a
  JOIN attempt_answers aa ON aa.attempt_id = a.id
  WHERE a.profile_id = sqlc.narg('profile_id')::uuid AND aa.answered_at IS NOT NULL
  GROUP BY aa.question_id
)
SELECT q.id
FROM questions q
LEFT JOIN seen ON seen.question_id = q.id
WHERE q.subject_id = sqlc.arg('subject_id')
  AND q.status = 'published' AND q.type = 'objective'
  AND (q.exam_id IS NULL OR q.exam_id = sqlc.arg('exam_id'))
  AND (cardinality(sqlc.arg('topic_ids')::uuid[]) = 0 OR q.topic_id = ANY (sqlc.arg('topic_ids')::uuid[]))
  AND (sqlc.narg('year')::int IS NULL OR q.year = sqlc.narg('year')::int)
ORDER BY coalesce(seen.times, 0), random()
LIMIT sqlc.arg('max_rows');

-- name: PickMissedQuestionIDs :many
SELECT q.id
FROM missed_questions m
JOIN questions q ON q.id = m.question_id
WHERE m.profile_id = sqlc.arg('profile_id') AND m.cleared_at IS NULL
  AND q.subject_id = sqlc.arg('subject_id') AND q.status = 'published' AND q.type = 'objective'
ORDER BY m.last_seen_at, q.id
LIMIT sqlc.arg('max_rows');

-- name: PickBookmarkedQuestionIDs :many
SELECT q.id
FROM bookmarks b
JOIN questions q ON q.id = b.question_id
WHERE b.profile_id = sqlc.arg('profile_id')
  AND q.subject_id = sqlc.arg('subject_id') AND q.status = 'published' AND q.type = 'objective'
ORDER BY random()
LIMIT sqlc.arg('max_rows');

-- name: CountStudyBank :one
SELECT
  (SELECT count(*) FROM missed_questions m JOIN questions q ON q.id = m.question_id
    WHERE m.profile_id = sqlc.arg('profile_id') AND m.cleared_at IS NULL
      AND q.subject_id = sqlc.arg('subject_id') AND q.status = 'published' AND q.type = 'objective')::int AS missed,
  (SELECT count(*) FROM bookmarks b JOIN questions q ON q.id = b.question_id
    WHERE b.profile_id = sqlc.arg('profile_id')
      AND q.subject_id = sqlc.arg('subject_id') AND q.status = 'published' AND q.type = 'objective')::int AS bookmarked;

-- name: GetQuestionsWithKeys :many
-- The full record, answer key and explanation included. Only the attempt snapshot is built
-- from this; nothing reads it to answer a client directly.
SELECT q.id, q.topic_id, t.name AS topic_name, q.stem, q.lang, q.dir, q.passage_id, q.explanation,
       q.is_sample, q.year,
       m.id AS media_id, m.alt_text AS media_alt, m.width AS media_width, m.height AS media_height
FROM questions q
JOIN topics t ON t.id = q.topic_id
LEFT JOIN media_assets m ON m.id = q.media_id
WHERE q.id = ANY (sqlc.arg('ids')::uuid[]);

-- name: GetOptionsWithKeys :many
SELECT id, question_id, label, body, lang, dir, is_correct
FROM options
WHERE question_id = ANY (sqlc.arg('ids')::uuid[])
ORDER BY question_id, label;

-- name: GetPassagesByIDs :many
SELECT id, title, body, lang, dir FROM passages WHERE id = ANY (sqlc.arg('ids')::uuid[]);

-- name: QuestionExists :one
SELECT EXISTS (SELECT 1 FROM questions WHERE id = $1 AND status = 'published');

-- name: InsertPracticeAttempt :one
INSERT INTO attempts (profile_id, guest_session_id, kind, exam_id, year, snapshot, question_count, client_attempt_id, origin)
VALUES ($1, $2, 'practice', $3, $4, $5, $6, $7, $8)
RETURNING id, started_at;

-- name: GetAttemptByClientID :one
SELECT id FROM attempts WHERE profile_id = $1 AND client_attempt_id = $2;

-- name: InsertAttemptSubject :exec
INSERT INTO attempt_subjects (attempt_id, exam_subject_id, position, question_count) VALUES ($1, $2, 1, $3);

-- name: InsertAttemptAnswers :exec
INSERT INTO attempt_answers (attempt_id, question_id, exam_subject_id, position)
SELECT sqlc.arg('attempt_id'), u.question_id, sqlc.arg('exam_subject_id'), u.position::int
FROM unnest(sqlc.arg('question_ids')::uuid[]) WITH ORDINALITY AS u (question_id, position);

-- name: GetAttempt :one
SELECT id, profile_id, guest_session_id, kind, snapshot, question_count, started_at, submitted_at, status, correct_count
FROM attempts WHERE id = $1;

-- name: LockAttempt :one
SELECT id, profile_id, guest_session_id, kind, snapshot, question_count, started_at, submitted_at, status, correct_count
FROM attempts WHERE id = $1 FOR UPDATE;

-- name: ListAttemptAnswers :many
SELECT question_id, position, selected_option_id, is_correct, time_spent_ms, answered_at
FROM attempt_answers WHERE attempt_id = $1 ORDER BY position;

-- name: RecordPracticeAnswer :execrows
-- A practice answer is final once given, because the key is shown straight after it.
UPDATE attempt_answers
SET selected_option_id = $3, is_correct = $4, time_spent_ms = $5, version = version + 1, answered_at = now()
WHERE attempt_id = $1 AND question_id = $2 AND answered_at IS NULL;

-- name: FinishAttempt :exec
UPDATE attempts a
SET status = 'submitted', submitted_at = now(),
    correct_count = s.correct, score = s.correct, max_score = a.question_count,
    time_used_seconds = s.ms / 1000
FROM (
  SELECT count(*) FILTER (WHERE is_correct)::int AS correct, coalesce(sum(time_spent_ms), 0)::int AS ms
  FROM attempt_answers WHERE attempt_id = $1
) s
WHERE a.id = $1 AND a.status = 'in_progress';

-- name: SetAttemptSubjectScore :exec
UPDATE attempt_subjects s
SET correct_count = a.correct_count, score = a.score, max_score = a.max_score
FROM attempts a
WHERE a.id = s.attempt_id AND s.attempt_id = $1;

-- name: AbandonSurplusPracticeSets :exec
-- A student keeps at most a handful of unfinished sets; the oldest beyond that are closed.
-- Sets on a phone are left alone: their answers are still to come.
UPDATE attempts SET status = 'abandoned'
WHERE id IN (
  SELECT a.id FROM attempts a
  WHERE a.profile_id = sqlc.arg('profile_id') AND a.kind = 'practice' AND a.status = 'in_progress'
    AND a.origin = 'online'
  ORDER BY a.started_at DESC, a.id DESC
  OFFSET sqlc.arg('keep')
);

-- name: ListPracticeSets :many
SELECT a.id, a.status, a.question_count, a.started_at, a.submitted_at, a.correct_count,
       e.code AS exam_code, sub.slug AS subject_slug, es.name AS subject_name,
       (SELECT count(*) FROM attempt_answers aa WHERE aa.attempt_id = a.id AND aa.answered_at IS NOT NULL)::int AS answered_count
FROM attempts a
JOIN exams e ON e.id = a.exam_id
JOIN attempt_subjects s ON s.attempt_id = a.id
JOIN exam_subjects es ON es.id = s.exam_subject_id
JOIN subjects sub ON sub.id = es.subject_id
WHERE a.profile_id = sqlc.arg('profile_id') AND a.kind = 'practice'
  AND a.status = ANY (sqlc.arg('statuses')::text[])
  -- One still being done on a phone is carried on there, not here.
  AND (a.origin = 'online' OR a.status <> 'in_progress')
  AND (sqlc.narg('before_started_at')::timestamptz IS NULL
       OR (a.started_at, a.id) < (sqlc.narg('before_started_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY a.started_at DESC, a.id DESC
LIMIT sqlc.arg('max_rows');

-- name: AddTopicStats :exec
-- Adds a batch of marked answers to the running totals, one row per topic.
INSERT INTO topic_stats (profile_id, topic_id, attempted, correct, last_practised_at)
SELECT sqlc.arg('profile_id')::uuid, u.topic_id, count(*), count(*) FILTER (WHERE u.correct), now()
FROM (SELECT unnest(sqlc.arg('topic_ids')::uuid[]) AS topic_id, unnest(sqlc.arg('correct')::bool[]) AS correct) u
GROUP BY u.topic_id
ON CONFLICT (profile_id, topic_id) DO UPDATE
SET attempted = topic_stats.attempted + excluded.attempted, correct = topic_stats.correct + excluded.correct, last_practised_at = now();

-- name: MarkQuestionsMissed :exec
INSERT INTO missed_questions (profile_id, question_id)
SELECT sqlc.arg('profile_id')::uuid, unnest(sqlc.arg('question_ids')::uuid[])
ON CONFLICT (profile_id, question_id) DO UPDATE
SET correct_streak = 0, times_missed = missed_questions.times_missed + 1, last_seen_at = now(), cleared_at = NULL;

-- name: CreditMissedQuestions :exec
-- Right answers to questions in the missed bank; the second in a row clears one.
UPDATE missed_questions
SET correct_streak = least(correct_streak + 1, 2), last_seen_at = now(),
    cleared_at = CASE WHEN correct_streak + 1 >= 2 THEN now() ELSE NULL END
WHERE profile_id = sqlc.arg('profile_id') AND question_id = ANY (sqlc.arg('question_ids')::uuid[]) AND cleared_at IS NULL;

-- name: AddDailyUsageForProfile :exec
INSERT INTO daily_usage (profile_id, day, questions_served, questions_answered)
VALUES ($1, (now() AT TIME ZONE 'Africa/Lagos')::date, $2, $3)
ON CONFLICT (profile_id, day) WHERE profile_id IS NOT NULL DO UPDATE
SET questions_served = daily_usage.questions_served + excluded.questions_served,
    questions_answered = daily_usage.questions_answered + excluded.questions_answered;

-- name: AddDailyUsageForGuest :exec
INSERT INTO daily_usage (guest_session_id, day, questions_served, questions_answered)
VALUES ($1, (now() AT TIME ZONE 'Africa/Lagos')::date, $2, $3)
ON CONFLICT (guest_session_id, day) WHERE guest_session_id IS NOT NULL DO UPDATE
SET questions_served = daily_usage.questions_served + excluded.questions_served,
    questions_answered = daily_usage.questions_answered + excluded.questions_answered;

-- name: PutBookmark :exec
INSERT INTO bookmarks (profile_id, question_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: DeleteBookmark :exec
DELETE FROM bookmarks WHERE profile_id = $1 AND question_id = $2;

-- name: ListBookmarkedAmong :many
SELECT question_id FROM bookmarks WHERE profile_id = $1 AND question_id = ANY (sqlc.arg('ids')::uuid[]);

-- name: GetMediaAsset :one
SELECT id, kind, storage_path, content_type, byte_size FROM media_assets WHERE id = $1;

-- name: LockGuestSessionByID :one
SELECT id FROM guest_sessions WHERE id = $1 FOR UPDATE;

-- name: MoveGuestUsageToProfile :exec
-- When a guest trial is claimed, its days of activity become the student's, so the first
-- day of their streak is the day they actually started.
WITH moved AS (
  DELETE FROM daily_usage d WHERE d.guest_session_id = sqlc.arg('guest_session_id')::uuid
  RETURNING d.day, d.questions_served, d.questions_answered
)
INSERT INTO daily_usage (profile_id, day, questions_served, questions_answered)
SELECT sqlc.arg('profile_id')::uuid, m.day, m.questions_served, m.questions_answered FROM moved m
ON CONFLICT (profile_id, day) WHERE profile_id IS NOT NULL DO UPDATE
SET questions_served = daily_usage.questions_served + excluded.questions_served,
    questions_answered = daily_usage.questions_answered + excluded.questions_answered;
