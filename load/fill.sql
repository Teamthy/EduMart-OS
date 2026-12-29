-- Fills a throwaway database with about as much history as a busy term leaves behind, so the
-- load test meets tables of a realistic size. Run on a migrated and seeded database that is
-- used for nothing else (see load/README.md). Every question here is a meaningless placeholder.
\set ON_ERROR_STOP on
\timing off
BEGIN;

CREATE TEMP TABLE picked AS
SELECT s.id AS subject_id, es.id AS exam_subject_id, e.id AS exam_id, s.slug,
       (SELECT array_agg(t.id) FROM topics t WHERE t.subject_id = s.id) AS topics
FROM exam_subjects es JOIN exams e ON e.id = es.exam_id JOIN subjects s ON s.id = es.subject_id
WHERE e.code = 'utme' AND s.slug IN ('english-language', 'mathematics', 'physics', 'chemistry', 'biology');

INSERT INTO questions (subject_id, topic_id, stem, explanation, status, source, licence, external_key, published_at)
SELECT p.subject_id, p.topics[1 + n % array_length(p.topics, 1)],
       'Load test question ' || n || ' for ' || p.slug || '. ' || repeat('Some words of the usual length. ', 6),
       repeat('An explanation of the usual length. ', 8),
       'published', 'Load test', 'Load test only', 'load-' || p.slug || '-' || n, now()
FROM picked p CROSS JOIN generate_series(1, 2000) n;

INSERT INTO options (question_id, label, body, is_correct)
SELECT q.id, l.label, 'Choice ' || l.label || ' for this question', l.label = 'B'
FROM questions q CROSS JOIN (VALUES ('A'), ('B'), ('C'), ('D')) l(label)
WHERE q.external_key LIKE 'load-%';

-- 20,000 students, five practice sets each, ten answers a set: a million answers.
CREATE TEMP TABLE people AS SELECT gen_random_uuid() AS id, n FROM generate_series(1, 20000) n;
INSERT INTO profiles (id, first_name, terms_accepted_at, onboarded_at) SELECT id, 'Load', now(), now() FROM people;

CREATE TEMP TABLE bank AS
SELECT q.id, q.subject_id, row_number() OVER (PARTITION BY q.subject_id ORDER BY q.id) - 1 AS k
FROM questions q WHERE q.external_key LIKE 'load-%';
CREATE INDEX ON bank (subject_id, k);

CREATE TEMP TABLE sets AS
SELECT gen_random_uuid() AS id, people.id AS profile_id, people.n, p.exam_id, p.subject_id, p.exam_subject_id,
       (random() * 1990)::int AS first
FROM people CROSS JOIN picked p;
INSERT INTO attempts (id, profile_id, kind, exam_id, snapshot, question_count, status, started_at, submitted_at, correct_count)
SELECT id, profile_id, 'practice', exam_id, '{}', 10, 'submitted', now() - n * interval '5 minutes', now() - n * interval '5 minutes', 5 FROM sets;
INSERT INTO attempt_answers (attempt_id, question_id, exam_subject_id, position, is_correct, answered_at)
SELECT s.id, b.id, s.exam_subject_id, i, i % 2 = 0, now() - s.n * interval '5 minutes'
FROM sets s CROSS JOIN generate_series(1, 10) i
JOIN bank b ON b.subject_id = s.subject_id AND b.k = s.first + i - 1;
COMMIT;
ANALYZE;
