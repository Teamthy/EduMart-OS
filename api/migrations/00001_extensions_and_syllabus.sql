-- +goose Up
-- Every table has row level security enabled and no policies. The API connects with its own
-- database role, which owns these tables and so is not subject to RLS; any other role that
-- reaches the database (for example Supabase's anon or authenticated roles through PostgREST)
-- sees nothing. This is a second layer: authorisation itself lives in the Go service.

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS citext;

-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TABLE exams (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code       text NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9-]+$'),
  name       text NOT NULL,
  body       text NOT NULL,
  is_active  boolean NOT NULL DEFAULT true,
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE subjects (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug        text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  name        text NOT NULL,
  group_code  text NOT NULL,
  lang        text NOT NULL DEFAULT 'en',
  dir         text NOT NULL DEFAULT 'ltr' CHECK (dir IN ('ltr', 'rtl')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now()
);

-- A subject as one exam offers it: its name there, and whether students can see it yet.
CREATE TABLE exam_subjects (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  exam_id       uuid NOT NULL REFERENCES exams (id) ON DELETE CASCADE,
  subject_id    uuid NOT NULL REFERENCES subjects (id) ON DELETE RESTRICT,
  name          text NOT NULL,
  is_compulsory boolean NOT NULL DEFAULT false,
  is_listed     boolean NOT NULL DEFAULT true,
  sort_order    integer NOT NULL DEFAULT 0,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (exam_id, subject_id)
);
CREATE INDEX exam_subjects_subject_idx ON exam_subjects (subject_id);
CREATE INDEX exam_subjects_listing_idx ON exam_subjects (exam_id, sort_order) WHERE is_listed;

CREATE TABLE topics (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  subject_id uuid NOT NULL REFERENCES subjects (id) ON DELETE CASCADE,
  parent_id  uuid REFERENCES topics (id) ON DELETE CASCADE,
  slug       text NOT NULL CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
  name       text NOT NULL,
  sort_order integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (subject_id, slug)
);
CREATE INDEX topics_parent_idx ON topics (parent_id);

-- Which topics are on an exam's syllabus for a subject, and how heavily to draw from each.
CREATE TABLE exam_subject_topics (
  exam_subject_id uuid NOT NULL REFERENCES exam_subjects (id) ON DELETE CASCADE,
  topic_id        uuid NOT NULL REFERENCES topics (id) ON DELETE CASCADE,
  weight          integer NOT NULL DEFAULT 1 CHECK (weight > 0),
  PRIMARY KEY (exam_subject_id, topic_id)
);
CREATE INDEX exam_subject_topics_topic_idx ON exam_subject_topics (topic_id);

-- Exam formats are data. A row with exam_subject_id NULL is the exam-wide default; a row with
-- one set overrides it for that subject. Attempts record the version they were started under.
CREATE TABLE exam_configs (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  exam_id          uuid NOT NULL REFERENCES exams (id) ON DELETE CASCADE,
  exam_subject_id  uuid REFERENCES exam_subjects (id) ON DELETE CASCADE,
  version          integer NOT NULL DEFAULT 1 CHECK (version > 0),
  question_count   integer NOT NULL CHECK (question_count > 0),
  duration_seconds integer NOT NULL CHECK (duration_seconds > 0),
  -- For an exam-wide row, duration_scope says whether duration_seconds covers the whole sitting
  -- (UTME: one shared clock) or each paper.
  duration_scope   text NOT NULL DEFAULT 'paper' CHECK (duration_scope IN ('sitting', 'paper')),
  scoring          jsonb NOT NULL DEFAULT '{}'::jsonb,
  verification     text NOT NULL DEFAULT 'unverified' CHECK (verification IN ('unverified', 'confirmed')),
  notes            text NOT NULL DEFAULT '',
  is_active        boolean NOT NULL DEFAULT true,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (exam_id, exam_subject_id, version)
);
CREATE UNIQUE INDEX exam_configs_one_active_idx
  ON exam_configs (exam_id, exam_subject_id) NULLS NOT DISTINCT WHERE is_active;

CREATE TRIGGER exams_updated BEFORE UPDATE ON exams FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER subjects_updated BEFORE UPDATE ON subjects FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER exam_subjects_updated BEFORE UPDATE ON exam_subjects FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER topics_updated BEFORE UPDATE ON topics FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER exam_configs_updated BEFORE UPDATE ON exam_configs FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE exams ENABLE ROW LEVEL SECURITY;
ALTER TABLE subjects ENABLE ROW LEVEL SECURITY;
ALTER TABLE exam_subjects ENABLE ROW LEVEL SECURITY;
ALTER TABLE topics ENABLE ROW LEVEL SECURITY;
ALTER TABLE exam_subject_topics ENABLE ROW LEVEL SECURITY;
ALTER TABLE exam_configs ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE exam_configs;
DROP TABLE exam_subject_topics;
DROP TABLE topics;
DROP TABLE exam_subjects;
DROP TABLE subjects;
DROP TABLE exams;
DROP FUNCTION set_updated_at();
