-- +goose Up
-- An admin's adjustment carries an id chosen by the browser, so sending it again after a lost
-- reply finds the first one instead of moving the points twice.
ALTER TABLE wallet_entries ADD COLUMN client_request_id uuid;
CREATE UNIQUE INDEX wallet_entries_client_request_idx ON wallet_entries (profile_id, client_request_id)
  WHERE client_request_id IS NOT NULL;

-- +goose Down
DROP INDEX wallet_entries_client_request_idx;
ALTER TABLE wallet_entries DROP COLUMN client_request_id;
