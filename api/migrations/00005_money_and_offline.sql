-- +goose Up
-- All money is integer kobo. Prices and limits are rows so an admin can change them.
CREATE TABLE plans (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code          text NOT NULL UNIQUE CHECK (code ~ '^[a-z0-9-]+$'),
  name          text NOT NULL,
  price_kobo    bigint NOT NULL CHECK (price_kobo >= 0),
  currency      text NOT NULL DEFAULT 'NGN',
  -- NULL means the plan does not expire by duration (the free plan, or a season plan with ends_on).
  duration_days integer CHECK (duration_days > 0),
  ends_on       date,
  -- NULL means unlimited.
  daily_question_limit integer CHECK (daily_question_limit > 0),
  device_limit  integer NOT NULL DEFAULT 1 CHECK (device_limit > 0),
  allows_offline boolean NOT NULL DEFAULT false,
  is_active     boolean NOT NULL DEFAULT true,
  sort_order    integer NOT NULL DEFAULT 0,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE payments (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  -- Kept when the account is deleted (financial record), with the person detached.
  profile_id    uuid REFERENCES profiles (id) ON DELETE SET NULL,
  plan_id       uuid NOT NULL REFERENCES plans (id) ON DELETE RESTRICT,
  provider      text NOT NULL DEFAULT 'paystack',
  reference     text NOT NULL UNIQUE,
  amount_kobo   bigint NOT NULL CHECK (amount_kobo > 0),
  currency      text NOT NULL DEFAULT 'NGN',
  channel       text NOT NULL DEFAULT '',
  status        text NOT NULL DEFAULT 'pending'
                CHECK (status IN ('pending', 'succeeded', 'failed', 'abandoned', 'refunded')),
  provider_payload jsonb,
  paid_at       timestamptz,
  last_checked_at timestamptz,
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payments_profile_idx ON payments (profile_id, created_at DESC);
-- The reconciliation job's work list.
CREATE INDEX payments_pending_idx ON payments (created_at) WHERE status = 'pending';

CREATE TABLE subscriptions (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id  uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  plan_id     uuid NOT NULL REFERENCES plans (id) ON DELETE RESTRICT,
  -- One payment can create at most one subscription, whatever the webhook does.
  payment_id  uuid UNIQUE REFERENCES payments (id) ON DELETE SET NULL,
  status      text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'expired', 'cancelled')),
  starts_at   timestamptz NOT NULL DEFAULT now(),
  ends_at     timestamptz NOT NULL,
  expiry_warned_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at > starts_at)
);
CREATE UNIQUE INDEX subscriptions_one_active_idx ON subscriptions (profile_id) WHERE status = 'active';
CREATE INDEX subscriptions_expiry_idx ON subscriptions (ends_at) WHERE status = 'active';

-- Every provider event is recorded once. Processing an event and writing its row happen in one
-- transaction, so a repeated or delayed webhook finds the row and does nothing.
CREATE TABLE payment_events (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  provider      text NOT NULL,
  event_key     text NOT NULL,
  event_type    text NOT NULL,
  reference     text NOT NULL DEFAULT '',
  payload       jsonb NOT NULL,
  processed_at  timestamptz,
  received_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (provider, event_key)
);
CREATE INDEX payment_events_reference_idx ON payment_events (reference);

CREATE TABLE idempotency_keys (
  key           text NOT NULL,
  scope         text NOT NULL,
  owner_id      uuid NOT NULL,
  request_hash  bytea NOT NULL,
  status_code   integer,
  response_body bytea,
  created_at    timestamptz NOT NULL DEFAULT now(),
  expires_at    timestamptz NOT NULL,
  PRIMARY KEY (owner_id, scope, key)
);
CREATE INDEX idempotency_keys_expiry_idx ON idempotency_keys (expires_at);

-- A set a paid student has taken offline. The key that decrypts it is issued per download and
-- stops being honoured at expires_at or when revoked.
CREATE TABLE downloads (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  profile_id      uuid NOT NULL REFERENCES profiles (id) ON DELETE CASCADE,
  device_id       uuid REFERENCES devices (id) ON DELETE SET NULL,
  exam_subject_id uuid NOT NULL REFERENCES exam_subjects (id) ON DELETE CASCADE,
  year            integer,
  question_count  integer NOT NULL CHECK (question_count > 0),
  byte_size       bigint NOT NULL CHECK (byte_size > 0),
  content_etag    text NOT NULL,
  expires_at      timestamptz NOT NULL,
  revoked_at      timestamptz,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX downloads_profile_idx ON downloads (profile_id, created_at DESC);
CREATE INDEX downloads_exam_subject_idx ON downloads (exam_subject_id);

CREATE TRIGGER plans_updated BEFORE UPDATE ON plans FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER payments_updated BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER subscriptions_updated BEFORE UPDATE ON subscriptions FOR EACH ROW EXECUTE FUNCTION set_updated_at();

ALTER TABLE plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE payments ENABLE ROW LEVEL SECURITY;
ALTER TABLE subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE idempotency_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE downloads ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE downloads;
DROP TABLE idempotency_keys;
DROP TABLE payment_events;
DROP TABLE subscriptions;
DROP TABLE payments;
DROP TABLE plans;
