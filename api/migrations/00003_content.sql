-- +goose Up
-- A file is stored once, keyed by its checksum, and reused by any number of questions.
CREATE TABLE media_assets (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  kind         text NOT NULL CHECK (kind IN ('image', 'audio')),
  storage_path text NOT NULL UNIQUE,
  content_type text NOT NULL,
  byte_size    bigint NOT NULL CHECK (byte_size > 0),
  sha256       bytea NOT NULL UNIQUE,
  width        integer,
  height       integer,
  alt_text     text NOT NULL DEFAULT '',
  uploaded_by  uuid REFERENCES profiles (id) ON DELETE SET NULL,
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE passages (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  subject_id uuid NOT NULL REFERENCES subjects (id) ON DELETE RESTRICT,
  title      text NOT NULL DEFAULT '',
  body       text NOT NULL,
  lang       text NOT NULL DEFAULT 'en',
  dir        text NOT NULL DEFAULT 'ltr' CHECK (dir IN ('ltr', 'rtl')),
  media_id   uuid REFERENCES media_assets (id) ON DELETE SET NULL,
  source     text NOT NULL CHECK (btrim(source) <> ''),
  licence    text NOT NULL CHECK (btrim(licence) <> ''),
  external_key text UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX passages_subject_idx ON passages (subject_id);

-- A question belongs to a subject and topic, so one bank serves every exam that subject is
-- offered in. exam_id and year are set when it comes from a specific past paper.
CREATE TABLE questions (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  subject_id    uuid NOT NULL REFERENCES subjects (id) ON DELETE RESTRICT,
  topic_id      uuid REFERENCES topics (id) ON DELETE RESTRICT,
  exam_id       uuid REFERENCES exams (id) ON DELETE RESTRICT,
  year          integer CHECK (year BETWEEN 1970 AND 2100),
  type          text NOT NULL DEFAULT 'objective' CHECK (type IN ('objective', 'theory', 'practical')),
  stem          text NOT NULL CHECK (btrim(stem) <> ''),
  lang          text NOT NULL DEFAULT 'en',
  dir           text NOT NULL DEFAULT 'ltr' CHECK (dir IN ('ltr', 'rtl')),
  passage_id    uuid REFERENCES passages (id) ON DELETE RESTRICT,
  media_id      uuid REFERENCES media_assets (id) ON DELETE RESTRICT,
  difficulty    smallint NOT NULL DEFAULT 2 CHECK (difficulty BETWEEN 1 AND 3),
  explanation   text NOT NULL DEFAULT '',
  model_answer  text NOT NULL DEFAULT '',
  marking_guide text NOT NULL DEFAULT '',
  max_marks     integer CHECK (max_marks > 0),
  status        text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'in_review', 'published', 'retired')),
  -- Source and licence are required for every question, whatever its status.
  source        text NOT NULL CHECK (btrim(source) <> ''),
  licence       text NOT NULL CHECK (btrim(licence) <> ''),
  is_sample     boolean NOT NULL DEFAULT false,
  -- Stable key for content loaded from files, so re-running an import or the seed updates
  -- rather than duplicates.
  external_key  text UNIQUE,
  -- Lower-cased, whitespace- and punctuation-collapsed stem, written by the API. The hash finds
  -- exact duplicates; the trigram index finds near ones.
  stem_norm     text NOT NULL DEFAULT '',
  stem_hash     bytea NOT NULL DEFAULT '\x'::bytea,
  created_by    uuid REFERENCES profiles (id) ON DELETE SET NULL,
  reviewed_by   uuid REFERENCES profiles (id) ON DELETE SET NULL,
  published_at  timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  -- Nothing is published without a topic, an explanation and a reviewer's timestamp.
  CONSTRAINT questions_publishable CHECK (
    status <> 'published'
    OR (topic_id IS NOT NULL AND published_at IS NOT NULL
        AND (btrim(explanation) <> '' OR type <> 'objective')
        AND (btrim(model_answer) <> '' OR type = 'objective'))
  )
);
CREATE INDEX questions_draw_idx ON questions (subject_id, topic_id) WHERE status = 'published';
CREATE INDEX questions_paper_idx ON questions (exam_id, subject_id, year) WHERE status = 'published' AND year IS NOT NULL;
CREATE INDEX questions_status_idx ON questions (status, updated_at DESC);
CREATE INDEX questions_stem_hash_idx ON questions (stem_hash);
CREATE INDEX questions_stem_trgm_idx ON questions USING gin (stem_norm gin_trgm_ops);
CREATE INDEX questions_passage_idx ON questions (passage_id) WHERE passage_id IS NOT NULL;
CREATE INDEX questions_topic_idx ON questions (topic_id);

CREATE TABLE options (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  question_id uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  label       text NOT NULL CHECK (label IN ('A', 'B', 'C', 'D', 'E')),
  body        text NOT NULL CHECK (btrim(body) <> ''),
  lang        text,
  dir         text CHECK (dir IN ('ltr', 'rtl')),
  media_id    uuid REFERENCES media_assets (id) ON DELETE RESTRICT,
  is_correct  boolean NOT NULL DEFAULT false,
  UNIQUE (question_id, label)
);
-- At most one correct option per question. (That an objective question has exactly one is
-- checked by the service before it can be published.)
CREATE UNIQUE INDEX options_one_correct_idx ON options (question_id) WHERE is_correct;

CREATE TABLE question_revisions (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  question_id uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  snapshot    jsonb NOT NULL,
  changed_by  uuid REFERENCES profiles (id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX question_revisions_question_idx ON question_revisions (question_id, created_at DESC);

CREATE TABLE import_batches (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  created_by    uuid REFERENCES profiles (id) ON DELETE SET NULL,
  filename      text NOT NULL,
  format        text NOT NULL CHECK (format IN ('csv', 'json', 'text')),
  status        text NOT NULL DEFAULT 'uploaded'
                CHECK (status IN ('uploaded', 'parsing', 'preview', 'committing', 'committed', 'failed', 'discarded')),
  total_rows    integer NOT NULL DEFAULT 0,
  valid_rows    integer NOT NULL DEFAULT 0,
  error_rows    integer NOT NULL DEFAULT 0,
  duplicate_rows integer NOT NULL DEFAULT 0,
  error         text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX import_batches_created_idx ON import_batches (created_at DESC);

CREATE TABLE import_rows (
  id                     bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  batch_id               uuid NOT NULL REFERENCES import_batches (id) ON DELETE CASCADE,
  row_number             integer NOT NULL,
  raw                    jsonb NOT NULL,
  parsed                 jsonb,
  errors                 jsonb NOT NULL DEFAULT '[]'::jsonb,
  duplicate_of           uuid REFERENCES questions (id) ON DELETE SET NULL,
  duplicate_similarity   real,
  question_id            uuid REFERENCES questions (id) ON DELETE SET NULL,
  UNIQUE (batch_id, row_number)
);

CREATE TABLE question_reports (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  question_id  uuid NOT NULL REFERENCES questions (id) ON DELETE CASCADE,
  reporter_id  uuid REFERENCES profiles (id) ON DELETE SET NULL,
  reason       text NOT NULL CHECK (reason IN ('wrong_answer', 'unclear', 'typo', 'bad_explanation', 'other')),
  note         text NOT NULL DEFAULT '',
  status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved', 'rejected')),
  resolution   text NOT NULL DEFAULT '',
  resolved_by  uuid REFERENCES profiles (id) ON DELETE SET NULL,
  resolved_at  timestamptz,
  reporter_notified_at timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX question_reports_queue_idx ON question_reports (created_at) WHERE status = 'open';
CREATE INDEX question_reports_question_idx ON question_reports (question_id);
CREATE INDEX question_reports_reporter_idx ON question_reports (reporter_id, created_at DESC);

CREATE TABLE subject_requests (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id   uuid REFERENCES profiles (id) ON DELETE SET NULL,
  exam_id      uuid REFERENCES exams (id) ON DELETE SET NULL,
  subject_name text NOT NULL,
  year         integer,
  note         text NOT NULL DEFAULT '',
  created_at   timestamptz NOT NULL DEFAULT now()
);

-- The prescribed novel for Use of English changes between exam years.
CREATE TABLE novels (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  exam_id    uuid NOT NULL REFERENCES exams (id) ON DELETE CASCADE,
  exam_year  integer NOT NULL,
  title      text NOT NULL,
  author     text NOT NULL DEFAULT '',
  summary    text NOT NULL DEFAULT '',
  topic_id   uuid REFERENCES topics (id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (exam_id, exam_year)
);

CREATE TRIGGER passages_updated BEFORE UPDATE ON passages FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER questions_updated BEFORE UPDATE ON questions FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER import_batches_updated BEFORE UPDATE ON import_batches FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER novels_updated BEFORE UPDATE ON novels FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE media_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE passages ENABLE ROW LEVEL SECURITY;
ALTER TABLE questions ENABLE ROW LEVEL SECURITY;
ALTER TABLE options ENABLE ROW LEVEL SECURITY;
ALTER TABLE question_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE import_rows ENABLE ROW LEVEL SECURITY;
ALTER TABLE question_reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE subject_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE novels ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE novels;
DROP TABLE subject_requests;
DROP TABLE question_reports;
DROP TABLE import_rows;
DROP TABLE import_batches;
DROP TABLE question_revisions;
DROP TABLE options;
DROP TABLE questions;
DROP TABLE passages;
DROP TABLE media_assets;
