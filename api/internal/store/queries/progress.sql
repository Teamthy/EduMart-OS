-- The student's dashboard. Everything here reads the running totals kept when answers are
-- scored (topic_stats, daily_usage, missed_questions); nothing scans attempt_answers.

-- name: GetProgressTotals :one
SELECT
  (SELECT coalesce(sum(ts.attempted), 0) FROM topic_stats ts WHERE ts.profile_id = sqlc.arg('profile_id')::uuid)::int AS attempted,
  (SELECT coalesce(sum(ts.correct), 0) FROM topic_stats ts WHERE ts.profile_id = sqlc.arg('profile_id')::uuid)::int AS correct,
  (SELECT count(*) FROM attempts a
    WHERE a.profile_id = sqlc.arg('profile_id')::uuid AND a.kind = 'practice' AND a.status = 'submitted')::int AS practice_sets,
  (SELECT count(*) FROM attempts a
    WHERE a.profile_id = sqlc.arg('profile_id')::uuid AND a.kind = 'mock'
      AND a.status IN ('submitted', 'auto_submitted'))::int AS mock_exams,
  -- The student's calendar day, from the same clock and zone daily_usage is written with.
  (now() AT TIME ZONE 'Africa/Lagos')::date AS today;

-- name: ListActiveDays :many
-- Days on which the student answered at least one question, newest first.
SELECT day, questions_answered
FROM daily_usage
WHERE profile_id = sqlc.arg('profile_id')::uuid AND questions_answered > 0
ORDER BY day DESC
LIMIT sqlc.arg('max_rows');

-- name: ListSubjectProgress :many
-- One row per subject the student has answered in. A subject is named as the student's own
-- exam names it, or failing that as the first exam that lists it does.
WITH totals AS (
  SELECT t.subject_id, sum(ts.attempted)::int AS attempted, sum(ts.correct)::int AS correct,
         max(ts.last_practised_at) AS last_practised_at
  FROM topic_stats ts
  JOIN topics t ON t.id = ts.topic_id
  WHERE ts.profile_id = sqlc.arg('profile_id')::uuid
  GROUP BY t.subject_id
)
SELECT s.slug AS subject_slug, pick.name AS subject_name, pick.exam_code,
       tot.attempted, tot.correct, tot.last_practised_at::timestamptz AS last_practised_at,
       (SELECT count(*) FROM missed_questions m JOIN questions q ON q.id = m.question_id
         WHERE m.profile_id = sqlc.arg('profile_id')::uuid AND m.cleared_at IS NULL
           AND q.subject_id = s.id AND q.status = 'published' AND q.type = 'objective')::int AS missed
FROM totals tot
JOIN subjects s ON s.id = tot.subject_id
JOIN LATERAL (
  SELECT es.name, e.code AS exam_code
  FROM exam_subjects es
  JOIN exams e ON e.id = es.exam_id
  WHERE es.subject_id = s.id AND es.is_listed AND e.is_active
  ORDER BY (e.code = sqlc.narg('target_exam_code')::text) DESC NULLS LAST, e.sort_order, e.code
  LIMIT 1
) pick ON true
ORDER BY tot.last_practised_at DESC NULLS LAST, s.slug;

-- name: ListWeakTopics :many
-- Topics answered often enough to judge, where fewer than the given share were right, weakest
-- first. Only topics that still have questions to practise.
SELECT t.id AS topic_id, t.name AS topic_name, s.slug AS subject_slug, pick.name AS subject_name,
       pick.exam_code, ts.attempted, ts.correct
FROM topic_stats ts
JOIN topics t ON t.id = ts.topic_id
JOIN subjects s ON s.id = t.subject_id
JOIN LATERAL (
  SELECT es.name, e.code AS exam_code
  FROM exam_subjects es
  JOIN exams e ON e.id = es.exam_id
  WHERE es.subject_id = s.id AND es.is_listed AND e.is_active
  ORDER BY (e.code = sqlc.narg('target_exam_code')::text) DESC NULLS LAST, e.sort_order, e.code
  LIMIT 1
) pick ON true
WHERE ts.profile_id = sqlc.arg('profile_id')::uuid
  AND ts.attempted >= sqlc.arg('min_attempted')::int
  AND ts.correct * 100 < ts.attempted * sqlc.arg('below_percent')::int
  AND EXISTS (SELECT 1 FROM questions q
               WHERE q.topic_id = t.id AND q.status = 'published' AND q.type = 'objective')
ORDER BY ts.correct::float8 / ts.attempted, ts.attempted DESC, t.id
LIMIT sqlc.arg('max_rows');

-- name: ListRecentMockScores :many
-- Finished mock exams, newest first, for the score trend.
SELECT a.id, a.submitted_at, a.score, a.max_score, e.code AS exam_code,
       (a.snapshot ->> 'mode')::text AS mode,
       (SELECT array_agg(es.name ORDER BY s.position)::text[]
          FROM attempt_subjects s JOIN exam_subjects es ON es.id = s.exam_subject_id
         WHERE s.attempt_id = a.id) AS subject_names
FROM attempts a
JOIN exams e ON e.id = a.exam_id
WHERE a.profile_id = sqlc.arg('profile_id')::uuid AND a.kind = 'mock'
  AND a.status IN ('submitted', 'auto_submitted')
  AND a.score IS NOT NULL AND a.max_score > 0 AND a.submitted_at IS NOT NULL
ORDER BY a.submitted_at DESC, a.id DESC
LIMIT sqlc.arg('max_rows');

-- name: ListChosenSubjects :many
-- The subjects the student picked at setup that have something to practise, in syllabus order.
SELECT s.slug AS subject_slug, es.name AS subject_name, e.code AS exam_code
FROM profile_subjects ps
JOIN exam_subjects es ON es.id = ps.exam_subject_id
JOIN subjects s ON s.id = es.subject_id
JOIN exams e ON e.id = es.exam_id
WHERE ps.profile_id = sqlc.arg('profile_id')::uuid AND es.is_listed AND e.is_active
  AND EXISTS (SELECT 1 FROM questions q
               WHERE q.subject_id = s.id AND q.status = 'published' AND q.type = 'objective')
ORDER BY es.sort_order, es.name;
