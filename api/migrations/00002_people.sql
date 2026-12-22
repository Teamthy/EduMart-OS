-- +goose Up
-- profiles.id is the Supabase Auth user id (the token's `sub`). There is deliberately no foreign
-- key into the auth schema: the API's role has no rights there, and a profile must be deletable
-- on its own for account deletion.
CREATE TABLE profiles (
  id                   uuid PRIMARY KEY,
  first_name           text NOT NULL DEFAULT '',
  target_exam_id       uuid REFERENCES exams (id) ON DELETE SET NULL,
  exam_year            integer CHECK (exam_year BETWEEN 2020 AND 2100),
  exam_date            date,
  target_score         integer CHECK (target_score >= 0),
  -- Data minimisation: we store whether the student said they are under 18, not a birth date.
  is_under_18          boolean,
  guardian_consent_at  timestamptz,
  terms_accepted_at    timestamptz,
  settings             jsonb NOT NULL DEFAULT '{}'::jsonb,
  status               text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
  onboarded_at         timestamptz,
  created_at           timestamptz NOT NULL DEFAULT now(),
  updated_at           timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX profiles_target_exam_idx ON profiles (target_exam_id);

-- The student's chosen subject combination per exam.
CREATE TABLE profile_subjects (
  profile_id      uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  exam_subject_id uuid NOT NULL REFERENCES exam_subjects (id) ON DELETE CASCADE,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile_id, exam_subject_id)
);
CREATE INDEX profile_subjects_exam_subject_idx ON profile_subjects (exam_subject_id);

-- Everyone is a student. Staff roles are extra rows; absence of a row means no staff access.
CREATE TABLE roles (
  profile_id uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  role       text NOT NULL CHECK (role IN ('editor', 'reviewer', 'admin')),
  granted_by uuid REFERENCES profiles (id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (profile_id, role)
);

CREATE TABLE devices (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id   uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  device_key   text NOT NULL,
  label        text NOT NULL DEFAULT '',
  last_seen_at timestamptz NOT NULL DEFAULT now(),
  revoked_at   timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (profile_id, device_key)
);
CREATE INDEX devices_active_idx ON devices (profile_id, last_seen_at DESC) WHERE revoked_at IS NULL;

-- A visitor's one free practice set. Only a hash of the token is stored.
CREATE TABLE guest_sessions (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  token_hash  bytea NOT NULL UNIQUE,
  claimed_by  uuid REFERENCES profiles (id) ON DELETE SET NULL,
  claimed_at  timestamptz,
  expires_at  timestamptz NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX guest_sessions_expiry_idx ON guest_sessions (expires_at);

-- Append-only. actor_id is kept without a foreign key so the record of who changed what
-- survives that person's account being deleted.
CREATE TABLE audit_log (
  id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  actor_id    uuid,
  actor_role  text NOT NULL DEFAULT '',
  action      text NOT NULL,
  entity_type text NOT NULL,
  entity_id   text NOT NULL,
  before      jsonb,
  after       jsonb,
  request_id  text NOT NULL DEFAULT '',
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_entity_idx ON audit_log (entity_type, entity_id, created_at DESC);
CREATE INDEX audit_log_actor_idx ON audit_log (actor_id, created_at DESC);

CREATE TRIGGER profiles_updated BEFORE UPDATE ON profiles FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE profiles ENABLE ROW LEVEL SECURITY;
ALTER TABLE profile_subjects ENABLE ROW LEVEL SECURITY;
ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE devices ENABLE ROW LEVEL SECURITY;
ALTER TABLE guest_sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_log ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE audit_log;
DROP TABLE guest_sessions;
DROP TABLE devices;
DROP TABLE roles;
DROP TABLE profile_subjects;
DROP TABLE profiles;
