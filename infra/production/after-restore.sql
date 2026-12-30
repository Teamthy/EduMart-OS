-- Run in the SQL Editor after a backup has been restored. A backup is older than now, so it
-- brings back accounts that students deleted since it was made. This deletes them again.
--
-- Before restoring, save the result of:
--   SELECT string_agg(profile_id::text, ',') FROM deleted_accounts;
-- and put it between the quotes below. Deletions after that moment have to be added by hand.
BEGIN;

CREATE TEMP TABLE gone ON COMMIT DROP AS
SELECT id::uuid FROM unnest(string_to_array('PASTE_IDS_HERE', ',')) AS id;

INSERT INTO public.deleted_accounts (profile_id) SELECT id FROM gone ON CONFLICT DO NOTHING;
DELETE FROM public.guest_sessions WHERE claimed_by IN (SELECT id FROM gone);
DELETE FROM public.profiles WHERE id IN (SELECT id FROM gone);
DELETE FROM auth.users WHERE id IN (SELECT id FROM gone);

COMMIT;

-- Must be 0 and 0.
SELECT (SELECT count(*) FROM public.profiles p JOIN public.deleted_accounts d ON d.profile_id = p.id) AS profiles_left,
       (SELECT count(*) FROM auth.users u JOIN public.deleted_accounts d ON d.profile_id = u.id) AS sign_ins_left;
