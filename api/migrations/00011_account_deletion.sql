-- +goose Up
-- Accounts their owner deleted: an account id and a date, with nothing left that they refer to.
-- A sign-in token outlives its account by up to an hour, and an account is made the first time
-- a token is seen, so without this list the old token would bring the account back. It is also
-- what has to be deleted again after a backup is restored.
CREATE TABLE deleted_accounts (
  profile_id uuid PRIMARY KEY,
  deleted_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE deleted_accounts ENABLE ROW LEVEL SECURITY;

-- Deleting a row looks up everything that refers to it. Each of these was a read of the whole
-- table.
CREATE INDEX roles_granted_by_idx ON roles (granted_by) WHERE granted_by IS NOT NULL;
CREATE INDEX guest_sessions_claimed_by_idx ON guest_sessions (claimed_by) WHERE claimed_by IS NOT NULL;
CREATE INDEX media_assets_uploaded_by_idx ON media_assets (uploaded_by) WHERE uploaded_by IS NOT NULL;
CREATE INDEX questions_created_by_idx ON questions (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX questions_reviewed_by_idx ON questions (reviewed_by) WHERE reviewed_by IS NOT NULL;
CREATE INDEX question_revisions_changed_by_idx ON question_revisions (changed_by) WHERE changed_by IS NOT NULL;
CREATE INDEX import_batches_created_by_idx ON import_batches (created_by) WHERE created_by IS NOT NULL;
CREATE INDEX question_reports_resolved_by_idx ON question_reports (resolved_by) WHERE resolved_by IS NOT NULL;
CREATE INDEX subject_requests_profile_idx ON subject_requests (profile_id) WHERE profile_id IS NOT NULL;
CREATE INDEX subscriptions_profile_idx ON subscriptions (profile_id);
CREATE INDEX downloads_device_idx ON downloads (device_id) WHERE device_id IS NOT NULL;
CREATE INDEX wallet_entries_attempt_idx ON wallet_entries (attempt_id) WHERE attempt_id IS NOT NULL;

-- +goose Down
DROP INDEX wallet_entries_attempt_idx;
DROP INDEX downloads_device_idx;
DROP INDEX subscriptions_profile_idx;
DROP INDEX subject_requests_profile_idx;
DROP INDEX question_reports_resolved_by_idx;
DROP INDEX import_batches_created_by_idx;
DROP INDEX question_revisions_changed_by_idx;
DROP INDEX questions_reviewed_by_idx;
DROP INDEX questions_created_by_idx;
DROP INDEX media_assets_uploaded_by_idx;
DROP INDEX guest_sessions_claimed_by_idx;
DROP INDEX roles_granted_by_idx;
DROP TABLE deleted_accounts;
