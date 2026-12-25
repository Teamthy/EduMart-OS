-- +goose Up
-- Money is points: a student tops up in naira through Paystack and is credited points, and
-- points are what get spent. The plans and subscriptions tables of migration 5 are left in
-- place, unused.

-- Every number the points model runs on, in one row an admin can change. Nothing here is a
-- constant in code.
--
-- ALL OF THESE ARE PLACEHOLDERS the owner has still to confirm.
CREATE TABLE pricing (
  id                        boolean PRIMARY KEY DEFAULT true CHECK (id),
  -- Points credited for each naira paid.
  points_per_naira          integer NOT NULL DEFAULT 1 CHECK (points_per_naira > 0),
  -- A top-up is a whole number of naira between these two.
  topup_min_naira           integer NOT NULL DEFAULT 200 CHECK (topup_min_naira > 0),
  topup_max_naira           integer NOT NULL DEFAULT 20000,
  -- Amounts the screen offers as buttons.
  topup_presets_naira       integer[] NOT NULL DEFAULT '{200,500,1000,2000}',
  -- What every student gets without paying: practice questions per Africa/Lagos day, and
  -- mock exams in all.
  free_questions_per_day    integer NOT NULL DEFAULT 20 CHECK (free_questions_per_day >= 0),
  free_mock_exams           integer NOT NULL DEFAULT 1 CHECK (free_mock_exams >= 0),
  -- What it costs to go beyond that.
  points_per_extra_question integer NOT NULL DEFAULT 1 CHECK (points_per_extra_question >= 0),
  points_per_sitting_mock   integer NOT NULL DEFAULT 50 CHECK (points_per_sitting_mock >= 0),
  points_per_subject_mock   integer NOT NULL DEFAULT 20 CHECK (points_per_subject_mock >= 0),
  updated_at                timestamptz NOT NULL DEFAULT now(),
  CHECK (topup_max_naira >= topup_min_naira),
  -- Keeps naira x 100 kobo and naira x points well inside what an integer holds.
  CHECK (topup_max_naira <= 1000000 AND points_per_naira <= 1000)
);
INSERT INTO pricing DEFAULT VALUES;
CREATE TRIGGER pricing_updated BEFORE UPDATE ON pricing FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- One balance per person. It can never be negative: the code checks, and so does the table.
CREATE TABLE wallets (
  profile_id uuid PRIMARY KEY REFERENCES profiles (id) ON DELETE CASCADE,
  balance    bigint NOT NULL DEFAULT 0 CHECK (balance >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER wallets_updated BEFORE UPDATE ON wallets FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Every change to a balance, in order. Rows are only ever added: the service has no query
-- that changes or removes one. balance_after is the balance the change left, so the newest
-- row of a wallet always equals its balance and the deltas always add up to it.
CREATE TABLE wallet_entries (
  id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  profile_id    uuid NOT NULL REFERENCES wallets (profile_id) ON DELETE CASCADE,
  delta         bigint NOT NULL CHECK (delta <> 0),
  balance_after bigint NOT NULL CHECK (balance_after >= 0),
  kind          text NOT NULL CHECK (kind IN ('topup', 'spend', 'refund', 'adjustment')),
  -- What the change was for: the payment that was credited, the practice set or mock exam
  -- that was paid for, or the admin who adjusted the balance and why.
  payment_id    uuid REFERENCES payments (id) ON DELETE SET NULL,
  attempt_id    uuid REFERENCES attempts (id) ON DELETE SET NULL,
  actor_id      uuid REFERENCES profiles (id) ON DELETE SET NULL,
  note          text NOT NULL DEFAULT '',
  created_at    timestamptz NOT NULL DEFAULT now(),
  CHECK (kind <> 'topup' OR delta > 0),
  CHECK (kind <> 'spend' OR delta < 0)
);
CREATE INDEX wallet_entries_profile_idx ON wallet_entries (profile_id, id DESC);
-- A payment is credited once and a set or exam is charged once, whatever races happen above.
CREATE UNIQUE INDEX wallet_entries_one_topup_idx ON wallet_entries (payment_id) WHERE kind = 'topup';
CREATE UNIQUE INDEX wallet_entries_one_spend_idx ON wallet_entries (attempt_id) WHERE kind = 'spend';
CREATE INDEX wallet_entries_actor_idx ON wallet_entries (actor_id) WHERE actor_id IS NOT NULL;

ALTER TABLE payments
  -- A top-up buys points, not a plan.
  ALTER COLUMN plan_id DROP NOT NULL,
  -- The points this payment credits, fixed when the payment is opened: a later change of
  -- rate never alters a payment already under way.
  ADD COLUMN points bigint NOT NULL DEFAULT 0 CHECK (points >= 0),
  -- Chosen by the client. Repeating it returns the payment already created, the way
  -- attempts.client_attempt_id does for practice sets and mock exams.
  ADD COLUMN client_request_id uuid,
  -- The provider's checkout page for this payment. Empty until the provider has answered.
  ADD COLUMN authorization_url text NOT NULL DEFAULT '',
  -- Why a payment failed: the provider's reason, or ours (amount_mismatch, currency_mismatch).
  ADD COLUMN failure_reason text NOT NULL DEFAULT '',
  -- Set when a person has to look: money arrived that does not match, a refund, a dispute.
  ADD COLUMN needs_review boolean NOT NULL DEFAULT false,
  ADD COLUMN review_reason text NOT NULL DEFAULT '',
  ADD CONSTRAINT payments_client_request_key UNIQUE (profile_id, client_request_id);
CREATE INDEX payments_needs_review_idx ON payments (created_at DESC) WHERE needs_review;

ALTER TABLE pricing ENABLE ROW LEVEL SECURITY;
ALTER TABLE wallets ENABLE ROW LEVEL SECURITY;
ALTER TABLE wallet_entries ENABLE ROW LEVEL SECURITY;

-- +goose Down
-- plan_id goes back to NOT NULL, which fails while top-ups exist: rolling back past recorded
-- money is a decision for a person, not for a migration.
DROP TABLE wallet_entries;
DROP TABLE wallets;
DROP TABLE pricing;
DROP INDEX payments_needs_review_idx;
ALTER TABLE payments
  DROP CONSTRAINT payments_client_request_key,
  DROP COLUMN review_reason,
  DROP COLUMN needs_review,
  DROP COLUMN failure_reason,
  DROP COLUMN authorization_url,
  DROP COLUMN client_request_id,
  DROP COLUMN points,
  ALTER COLUMN plan_id SET NOT NULL;
