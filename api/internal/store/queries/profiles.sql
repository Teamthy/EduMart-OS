-- name: LockAccount :exec
-- Held while an account is made or deleted, so that one cannot slip in beside the other.
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg('profile_id')::uuid::text, 0));

-- name: EnsureProfile :exec
INSERT INTO profiles (id, first_name)
VALUES ($1, $2)
ON CONFLICT (id) DO NOTHING;

-- name: IsAccountDeleted :one
SELECT EXISTS (SELECT 1 FROM deleted_accounts WHERE profile_id = $1);

-- name: RecordAccountDeleted :exec
INSERT INTO deleted_accounts (profile_id) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: DeleteClaimedGuestSessions :exec
DELETE FROM guest_sessions WHERE claimed_by = sqlc.arg('profile_id')::uuid;

-- name: DeleteProfile :execrows
-- Takes everything that belongs to the student with it. Payments, reports, subject requests and
-- questions stay, with their link to the student cleared by the foreign keys.
DELETE FROM profiles WHERE id = $1;

-- name: GetProfile :one
SELECT p.id, p.first_name, e.code AS target_exam_code, p.exam_year, p.is_under_18,
       p.guardian_consent_at, p.terms_accepted_at, p.settings, p.status, p.onboarded_at
FROM profiles p
LEFT JOIN exams e ON e.id = p.target_exam_id
WHERE p.id = $1;

-- name: UpdateProfile :exec
UPDATE profiles SET
  first_name          = coalesce(sqlc.narg('first_name'), first_name),
  target_exam_id      = coalesce(sqlc.narg('target_exam_id'), target_exam_id),
  exam_year           = coalesce(sqlc.narg('exam_year'), exam_year),
  is_under_18         = coalesce(sqlc.narg('is_under_18'), is_under_18),
  guardian_consent_at = CASE
                          WHEN sqlc.narg('guardian_consent')::boolean IS NULL THEN guardian_consent_at
                          WHEN sqlc.narg('guardian_consent')::boolean THEN coalesce(guardian_consent_at, now())
                          ELSE NULL
                        END,
  terms_accepted_at   = CASE
                          WHEN sqlc.narg('terms_accepted')::boolean IS TRUE THEN coalesce(terms_accepted_at, now())
                          ELSE terms_accepted_at
                        END,
  settings            = coalesce(sqlc.narg('settings'), settings),
  onboarded_at        = CASE WHEN sqlc.arg('mark_onboarded')::boolean THEN coalesce(onboarded_at, now()) ELSE onboarded_at END
WHERE id = sqlc.arg('id');

-- name: ListRoles :many
SELECT role FROM roles WHERE profile_id = $1 ORDER BY role;

-- name: GrantRole :execrows
-- Reports whether the role was newly granted, so the caller audits a grant exactly once.
INSERT INTO roles (profile_id, role, granted_by)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: ListProfileSubjectIDs :many
SELECT ps.exam_subject_id
FROM profile_subjects ps
JOIN exam_subjects es ON es.id = ps.exam_subject_id
WHERE ps.profile_id = $1
ORDER BY es.sort_order;

-- name: DeleteProfileSubjects :exec
DELETE FROM profile_subjects WHERE profile_id = $1;

-- name: AddProfileSubjects :exec
INSERT INTO profile_subjects (profile_id, exam_subject_id)
SELECT sqlc.arg('profile_id'), unnest(sqlc.arg('exam_subject_ids')::uuid[]);
