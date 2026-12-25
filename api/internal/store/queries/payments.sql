-- ---- Pricing and allowance ----

-- name: GetPricing :one
SELECT * FROM pricing;

-- name: GetDailyUsage :one
-- Practice questions served today (the Africa/Lagos calendar day), and the database clock.
SELECT coalesce((SELECT d.questions_served FROM daily_usage d
                 WHERE d.profile_id = sqlc.arg('profile_id')::uuid AND d.day = (now() AT TIME ZONE 'Africa/Lagos')::date), 0)::int AS questions_served,
       now()::timestamptz AS server_time;

-- name: LockDailyUsage :one
-- Creates today's row if need be and locks it until the transaction ends, so two sets started
-- together are counted one after the other.
INSERT INTO daily_usage (profile_id, day, questions_served, questions_answered)
VALUES (sqlc.arg('profile_id')::uuid, (now() AT TIME ZONE 'Africa/Lagos')::date, 0, 0)
ON CONFLICT (profile_id, day) WHERE profile_id IS NOT NULL DO UPDATE
SET questions_served = daily_usage.questions_served
RETURNING questions_served, now()::timestamptz AS server_time;

-- name: CountMockAttempts :one
SELECT count(*)::int FROM attempts WHERE profile_id = sqlc.arg('profile_id')::uuid AND kind = 'mock';

-- name: LockProfile :one
-- Serialises one person's open payments and mock allowance. NO KEY UPDATE does not block rows
-- that merely refer to the profile.
SELECT now()::timestamptz AS server_time FROM profiles WHERE id = $1 FOR NO KEY UPDATE;

-- ---- Wallet ----

-- name: GetWalletBalance :one
SELECT coalesce((SELECT w.balance FROM wallets w WHERE w.profile_id = $1), 0)::bigint AS balance;

-- name: LockWallet :one
-- Creates the wallet if need be and locks it until the transaction ends. Every change to a
-- balance starts here, so changes to one wallet happen one after the other.
INSERT INTO wallets (profile_id) VALUES ($1)
ON CONFLICT (profile_id) DO UPDATE SET balance = wallets.balance
RETURNING balance;

-- name: SetWalletBalance :exec
UPDATE wallets SET balance = sqlc.arg('balance') WHERE profile_id = sqlc.arg('profile_id');

-- name: InsertWalletEntry :one
INSERT INTO wallet_entries (profile_id, delta, balance_after, kind, payment_id, attempt_id, actor_id, note, client_request_id)
VALUES (sqlc.arg('profile_id'), sqlc.arg('delta'), sqlc.arg('balance_after'), sqlc.arg('kind'),
        sqlc.narg('payment_id'), sqlc.narg('attempt_id'), sqlc.narg('actor_id'), sqlc.arg('note'), sqlc.narg('client_request_id'))
RETURNING id;

-- name: GetWalletEntryByRequest :one
SELECT delta, note FROM wallet_entries
WHERE profile_id = sqlc.arg('profile_id') AND client_request_id = sqlc.arg('client_request_id')::uuid;

-- name: ListWalletEntries :many
SELECT * FROM wallet_entries
WHERE profile_id = sqlc.arg('profile_id')
  AND (sqlc.narg('before_id')::bigint IS NULL OR id < sqlc.narg('before_id'))
ORDER BY id DESC
LIMIT sqlc.arg('max_rows');

-- name: GetTopupEntryIDForPayment :one
SELECT id FROM wallet_entries WHERE payment_id = sqlc.arg('payment_id')::uuid AND kind = 'topup';

-- ---- Payments ----

-- name: InsertPayment :one
INSERT INTO payments (profile_id, reference, amount_kobo, currency, points, client_request_id)
VALUES (sqlc.arg('profile_id')::uuid, sqlc.arg('reference'), sqlc.arg('amount_kobo'), sqlc.arg('currency'), sqlc.arg('points'), sqlc.arg('client_request_id')::uuid)
RETURNING id;

-- name: GetPaymentView :one
SELECT sqlc.embed(p), (p.created_at < now() - interval '1 minute')::boolean AS is_stale
FROM payments p
WHERE p.id = $1;

-- name: GetPaymentIDByClientRequest :one
SELECT id FROM payments WHERE profile_id = sqlc.arg('profile_id')::uuid AND client_request_id = sqlc.arg('client_request_id')::uuid;

-- name: GetPaymentIDByReference :one
SELECT id FROM payments WHERE reference = $1;

-- name: GetReusablePendingPaymentID :one
-- An unfinished checkout for the same amount and the same points that is still fresh: the
-- student is sent back to it instead of being given a second transaction.
SELECT id FROM payments
WHERE profile_id = sqlc.arg('profile_id')::uuid AND status = 'pending'
  AND authorization_url <> '' AND amount_kobo = sqlc.arg('amount_kobo') AND points = sqlc.arg('points')
  AND created_at > now() - make_interval(secs => sqlc.arg('max_age_seconds')::int)
ORDER BY created_at DESC
LIMIT 1;

-- name: CountPendingPayments :one
-- Unfinished payments that are recent enough to matter. Older ones are abandoned by the
-- reconciliation job, and must not lock a student out where that job is not running.
SELECT count(*)::int FROM payments
WHERE profile_id = sqlc.arg('profile_id')::uuid AND status = 'pending'
  AND created_at > now() - make_interval(secs => sqlc.arg('max_age_seconds')::int);

-- name: SetPaymentAuthorization :execrows
UPDATE payments SET authorization_url = sqlc.arg('authorization_url') WHERE id = sqlc.arg('id') AND status = 'pending';

-- name: DeleteUnstartedPayment :execrows
-- A payment the provider never accepted has no transaction behind it and nothing to keep.
DELETE FROM payments WHERE id = $1 AND status = 'pending' AND authorization_url = '';

-- name: ListPaymentsForProfile :many
SELECT * FROM payments p
WHERE p.profile_id = sqlc.arg('profile_id')::uuid
  AND (sqlc.narg('reference')::text IS NULL OR p.reference = sqlc.narg('reference'))
  AND (sqlc.narg('before_created_at')::timestamptz IS NULL
       OR (p.created_at, p.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg('max_rows');

-- name: ClaimPaymentCheck :execrows
-- One caller in any ten seconds wins the right to ask the provider about a pending payment.
UPDATE payments SET last_checked_at = now()
WHERE id = sqlc.arg('id') AND status = 'pending' AND authorization_url <> ''
  AND (last_checked_at IS NULL OR last_checked_at < now() - make_interval(secs => sqlc.arg('min_gap_seconds')::int));

-- name: LockPaymentByReference :one
SELECT * FROM payments WHERE reference = $1 FOR UPDATE;

-- name: MarkPaymentSucceeded :exec
UPDATE payments
SET status = 'succeeded', channel = sqlc.arg('channel'), paid_at = coalesce(sqlc.narg('paid_at')::timestamptz, now()),
    provider_payload = sqlc.arg('provider_payload'), failure_reason = '', last_checked_at = now()
WHERE id = sqlc.arg('id');

-- name: MarkPaymentFailed :exec
UPDATE payments
SET status = 'failed', failure_reason = sqlc.arg('failure_reason'), provider_payload = sqlc.arg('provider_payload'),
    last_checked_at = now()
WHERE id = sqlc.arg('id');

-- name: TouchPaymentChecked :exec
UPDATE payments SET last_checked_at = now() WHERE id = $1;

-- name: FlagPaymentForReview :exec
UPDATE payments SET needs_review = true, review_reason = sqlc.arg('review_reason') WHERE id = sqlc.arg('id');

-- name: FlagPaymentForReviewByReference :execrows
UPDATE payments SET needs_review = true, review_reason = sqlc.arg('review_reason') WHERE reference = sqlc.arg('reference');

-- name: ResolvePaymentReview :execrows
UPDATE payments SET needs_review = false, review_reason = ''
WHERE id = sqlc.arg('id') AND needs_review AND review_reason = sqlc.arg('review_reason');

-- name: ClearPaymentReview :exec
UPDATE payments SET needs_review = false, review_reason = '' WHERE id = $1;

-- name: MarkPaymentAbandoned :execrows
UPDATE payments SET status = 'abandoned', last_checked_at = now()
WHERE id = sqlc.arg('id') AND status = 'pending'
  AND created_at < now() - make_interval(secs => sqlc.arg('min_age_seconds')::int);

-- name: ListPaymentsToReconcile :many
-- Pending payments old enough that their webhook is overdue, and for the first day failed ones
-- too: the student may have paid with another card on the same checkout page. Least recently
-- checked first, so one that keeps failing cannot hold the others up.
SELECT id, reference, status,
       (created_at < now() - make_interval(secs => sqlc.arg('abandon_after_seconds')::int))::boolean AS is_stale
FROM payments
WHERE created_at < now() - make_interval(secs => sqlc.arg('min_age_seconds')::int)
  AND (status = 'pending'
       OR (status = 'failed' AND NOT needs_review
           AND created_at > now() - make_interval(secs => sqlc.arg('abandon_after_seconds')::int)))
ORDER BY last_checked_at NULLS FIRST, created_at
LIMIT sqlc.arg('max_rows');

-- ---- Provider events ----

-- name: InsertPaymentEvent :one
-- Returns nothing when the event is already recorded.
INSERT INTO payment_events (provider, event_key, event_type, reference, payload)
VALUES (sqlc.arg('provider'), sqlc.arg('event_key'), sqlc.arg('event_type'), sqlc.arg('reference'), sqlc.arg('payload'))
ON CONFLICT (provider, event_key) DO NOTHING
RETURNING id;

-- name: GetPaymentEvent :one
SELECT id, processed_at FROM payment_events WHERE provider = $1 AND event_key = $2;

-- name: MarkPaymentEventProcessed :exec
UPDATE payment_events SET processed_at = now() WHERE id = $1 AND processed_at IS NULL;

-- name: ListPaymentEventsByReference :many
SELECT id, event_type, received_at, processed_at
FROM payment_events
WHERE reference = $1 AND reference <> ''
ORDER BY id DESC
LIMIT 50;

-- ---- Admin ----

-- name: AdminListPayments :many
SELECT * FROM payments p
WHERE (sqlc.narg('status')::text IS NULL OR p.status = sqlc.narg('status'))
  AND (sqlc.narg('profile_id')::uuid IS NULL OR p.profile_id = sqlc.narg('profile_id'))
  AND (sqlc.narg('reference')::text IS NULL OR p.reference = sqlc.narg('reference'))
  AND (sqlc.narg('needs_review')::boolean IS NULL OR p.needs_review = sqlc.narg('needs_review'))
  AND (sqlc.narg('before_created_at')::timestamptz IS NULL
       OR (p.created_at, p.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
ORDER BY p.created_at DESC, p.id DESC
LIMIT sqlc.arg('max_rows');

-- name: AdminPaymentCounts :one
SELECT count(*) FILTER (WHERE status = 'pending')::int AS pending,
       count(*) FILTER (WHERE needs_review)::int AS needs_review
FROM payments
WHERE status = 'pending' OR needs_review;
