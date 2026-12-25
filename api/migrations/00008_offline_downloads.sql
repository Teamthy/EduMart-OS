-- +goose Up
-- A download is a practice set taken onto a phone. The set itself is an ordinary attempt with
-- origin 'offline': its questions are frozen, counted and charged like any other, and the
-- answers sent back later are marked against it here, never on the phone's word.
--
-- Supersedes the note in migration 5 about a key per download issued by the server: the phone
-- makes its own key, which cannot be read out of the browser, and drops it at expires_at.
ALTER TABLE downloads
  ADD COLUMN attempt_id uuid NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
  ADD CONSTRAINT downloads_attempt_key UNIQUE (attempt_id);

-- +goose Down
ALTER TABLE downloads DROP COLUMN attempt_id;
