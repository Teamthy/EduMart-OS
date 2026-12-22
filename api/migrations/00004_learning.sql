-- +goose Up
-- One row per practice set, mock exam or past paper. The questions drawn and the format in force
-- are frozen in `snapshot` at the start, so later edits to the bank or to exam_configs never
-- change what a student was asked or how they were scored.
CREATE TABLE attempts (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id        uuid REFERENCES profiles (id) ON DELETE CASCADE,
  guest_session_id  uuid REFERENCES guest_sessions (id) ON DELETE CASCADE,
  kind              text NOT NULL CHECK (kind IN ('practice', 'mock', 'past_paper')),
  is_timed          boolean NOT NULL DEFAULT false,
  exam_id           uuid NOT NULL REFERENCES exams (id) ON DELETE RESTRICT,
  year              integer,
  snapshot          jsonb NOT NULL,
  question_count    integer NOT NULL CHECK (question_count > 0),
  started_at        timestamptz NOT NULL DEFAULT now(),
  -- Set by the server at the start of a timed attempt and never moved.
  deadline_at       timestamptz,
  submitted_at      timestamptz,
  status            text NOT NULL DEFAULT 'in_progress'
                    CHECK (status IN ('in_progress', 'submitted', 'auto_submitted', 'abandoned')),
  correct_count     integer,
  score             numeric(7, 2),
  max_score         numeric(7, 2),
  time_used_seconds integer,
  origin            text NOT NULL DEFAULT 'online' CHECK (origin IN ('online', 'offline')),
  -- Chosen by the device for attempts made offline, so a batch uploaded twice lands once.
  client_attempt_id uuid,
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT attempts_one_owner CHECK ((profile_id IS NULL) <> (guest_session_id IS NULL)),
  CONSTRAINT attempts_timed_has_deadline CHECK (NOT is_timed OR deadline_at IS NOT NULL),
  UNIQUE (profile_id, client_attempt_id)
);
CREATE INDEX attempts_history_idx ON attempts (profile_id, started_at DESC, id DESC);
CREATE INDEX attempts_guest_idx ON attempts (guest_session_id) WHERE guest_session_id IS NOT NULL;
-- The worker's sweep for exams whose time has run out.
CREATE INDEX attempts_overdue_idx ON attempts (deadline_at) WHERE status = 'in_progress' AND deadline_at IS NOT NULL;
-- A student has at most one mock exam running.
CREATE UNIQUE INDEX attempts_one_open_mock_idx ON attempts (profile_id) WHERE status = 'in_progress' AND kind = 'mock';

CREATE TABLE attempt_subjects (
  attempt_id      uuid NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
  exam_subject_id uuid NOT NULL REFERENCES exam_subjects (id) ON DELETE RESTRICT,
  position        integer NOT NULL,
  question_count  integer NOT NULL CHECK (question_count > 0),
  correct_count   integer,
  score           numeric(7, 2),
  max_score       numeric(7, 2),
  PRIMARY KEY (attempt_id, exam_subject_id)
);
CREATE INDEX attempt_subjects_exam_subject_idx ON attempt_subjects (exam_subject_id);

-- One row per question in the attempt, created at the start. Saving an answer updates it.
CREATE TABLE attempt_answers (
  attempt_id         uuid NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
  question_id        uuid NOT NULL REFERENCES questions (id) ON DELETE RESTRICT,
  exam_subject_id    uuid REFERENCES exam_subjects (id) ON DELETE RESTRICT,
  position           integer NOT NULL,
  selected_option_id uuid REFERENCES options (id) ON DELETE RESTRICT,
  -- NULL until the answer is revealed (practice) or the attempt is scored (mock).
  is_correct         boolean,
  self_mark          integer CHECK (self_mark >= 0),
  time_spent_ms      integer NOT NULL DEFAULT 0 CHECK (time_spent_ms >= 0),
  -- Incremented on every save; a save carrying an older version is ignored, which makes
  -- retried and reordered requests harmless.
  version            integer NOT NULL DEFAULT 0,
  answered_at        timestamptz,
  PRIMARY KEY (attempt_id, question_id),
  UNIQUE (attempt_id, position)
);
CREATE INDEX attempt_answers_question_idx ON attempt_answers (question_id);

CREATE TABLE bookmarks (
  profile_id  uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  question_id uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile_id, question_id)
);
CREATE INDEX bookmarks_question_idx ON bookmarks (question_id);

-- A wrong answer puts the question here; it leaves after two correct answers in a row.
CREATE TABLE missed_questions (
  profile_id      uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  question_id     uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  correct_streak  smallint NOT NULL DEFAULT 0 CHECK (correct_streak BETWEEN 0 AND 2),
  times_missed    integer NOT NULL DEFAULT 1,
  last_seen_at    timestamptz NOT NULL DEFAULT now(),
  cleared_at      timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile_id, question_id)
);
CREATE INDEX missed_questions_due_idx ON missed_questions (profile_id, last_seen_at) WHERE cleared_at IS NULL;
CREATE INDEX missed_questions_question_idx ON missed_questions (question_id);

-- Running totals per student and topic, kept up to date when answers are scored. Weak topics,
-- the readiness estimate and "practise next" all read from here instead of scanning answers.
CREATE TABLE topic_stats (
  profile_id        uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  topic_id          uuid NOT NULL REFERENCES topics (id) ON DELETE CASCADE,
  attempted         integer NOT NULL DEFAULT 0 CHECK (attempted >= 0),
  correct           integer NOT NULL DEFAULT 0 CHECK (correct >= 0),
  last_practised_at timestamptz,
  PRIMARY KEY (profile_id, topic_id),
  CHECK (correct <= attempted)
);
CREATE INDEX topic_stats_topic_idx ON topic_stats (topic_id);

-- Questions served per day: enforces the free daily limit and is the source of the streak.
-- `day` is the calendar date in Africa/Lagos.
CREATE TABLE daily_usage (
  id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  profile_id       uuid REFERENCES profiles (id) ON DELETE CASCADE,
  guest_session_id uuid REFERENCES guest_sessions (id) ON DELETE CASCADE,
  day              date NOT NULL,
  questions_served integer NOT NULL DEFAULT 0 CHECK (questions_served >= 0),
  questions_answered integer NOT NULL DEFAULT 0 CHECK (questions_answered >= 0),
  CONSTRAINT daily_usage_one_owner CHECK ((profile_id IS NULL) <> (guest_session_id IS NULL))
);
CREATE UNIQUE INDEX daily_usage_profile_idx ON daily_usage (profile_id, day) WHERE profile_id IS NOT NULL;
CREATE UNIQUE INDEX daily_usage_guest_idx ON daily_usage (guest_session_id, day) WHERE guest_session_id IS NOT NULL;

CREATE TABLE study_plans (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id    uuid NOT NULL UNIQUE REFERENCES profiles (id) ON DELETE CASCADE,
  exam_id       uuid NOT NULL REFERENCES exams (id) ON DELETE RESTRICT,
  exam_date     date NOT NULL,
  target_score  integer NOT NULL CHECK (target_score > 0),
  generated_at  timestamptz NOT NULL DEFAULT now(),
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE study_plan_days (
  plan_id   uuid NOT NULL REFERENCES study_plans (id) ON DELETE CASCADE,
  day       date NOT NULL,
  items     jsonb NOT NULL,
  completed_at timestamptz,
  PRIMARY KEY (plan_id, day)
);

-- A link a student gives a parent. Only the token's hash is stored; revoking sets revoked_at.
CREATE TABLE share_links (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id  uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  kind        text NOT NULL DEFAULT 'parent_summary' CHECK (kind IN ('parent_summary')),
  token_hash  bytea NOT NULL UNIQUE,
  revoked_at  timestamptz,
  last_viewed_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX share_links_profile_idx ON share_links (profile_id);

CREATE TABLE notifications (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id  uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  kind        text NOT NULL,
  payload     jsonb NOT NULL DEFAULT '{}'::jsonb,
  read_at     timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_inbox_idx ON notifications (profile_id, created_at DESC);

CREATE TRIGGER attempts_updated BEFORE UPDATE ON attempts FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER study_plans_updated BEFORE UPDATE ON study_plans FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE attempt_subjects ENABLE ROW LEVEL SECURITY;
ALTER TABLE attempt_answers ENABLE ROW LEVEL SECURITY;
ALTER TABLE bookmarks ENABLE ROW LEVEL SECURITY;
ALTER TABLE missed_questions ENABLE ROW LEVEL SECURITY;
ALTER TABLE topic_stats ENABLE ROW LEVEL SECURITY;
ALTER TABLE daily_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE study_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE study_plan_days ENABLE ROW LEVEL SECURITY;
ALTER TABLE share_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE notifications;
DROP TABLE share_links;
DROP TABLE study_plan_days;
DROP TABLE study_plans;
DROP TABLE daily_usage;
DROP TABLE topic_stats;
DROP TABLE missed_questions;
DROP TABLE bookmarks;
DROP TABLE attempt_answers;
DROP TABLE attempt_subjects;
DROP TABLE attempts;
