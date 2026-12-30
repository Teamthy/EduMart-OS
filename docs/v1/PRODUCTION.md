# Going live

What the live app is made of, how to set it up, and what to do when something goes wrong. Staging
([STAGING.md](STAGING.md)) stays as it is: every change goes there first.

Nothing here exists yet. Each paid service is created only after the owner says yes to it by name.

## Before anything is paid for

These come from the owner. The live app is not useful without the first three.

- [ ] A web address (`DOMAIN` below)
- [ ] A Paystack account, checked by Paystack and with a live key
- [ ] Real questions, with permission to use them and the source and licence of each ([import guide](import/))
- [ ] Subject lists and exam formats confirmed against the current JAMB and WAEC documents
- [ ] A contact address for privacy requests, shown on the privacy page
- [ ] A lawyer's reading of the privacy page and terms (Nigeria Data Protection Act, students under 18)

## Parts and cost

Prices were looked up on 30 December 2026, in US dollars a month, before tax. Check them again when paying.

| Part | Service | Cost |
|---|---|---|
| Database and sign-in | Supabase project `edumart` on the Pro plan (backed up daily, kept 7 days, never paused) | 25 |
| API | Render web service `edumart-api`, Starter | 7 |
| Background worker | Render worker `edumart-worker`, Starter | about 7 |
| Request counting | Render Key Value `edumart-redis`, 256 MB. The workspace's one free store is in use | 10 |
| Website | Vercel Pro, project `edumart` | 20 |
| Email | Resend or similar, free up to about 100 a day | 0 |
| Error alerts and uptime checks | Sentry and an uptime service, free plans | 0 |

About **69** in all. The Pro plan covers the whole Supabase organisation: any other project left
running in it, `edumart-staging` included, adds about 10 a month each. A separate organisation for
the live project avoids that.

Put the database in Frankfurt, next to the API. Every page asks the database several things, so
the distance between those two matters more than the distance to the student.

## Setting it up, in order

1. **Database.** Create the Supabase project. In the SQL Editor run
   [`database-role.sql`](../../infra/production/database-role.sql) with a new long password.
   Database settings → Connection pooling: pool size **30**. During a release the old and the new
   API are both connected (2 × 8), and so can be two workers (2 × 5), with 2 for the migration.
   `DATABASE_URL` is the *session* pooler address (port 5432) with user `edumart_api.<project ref>`.
2. **Sign-in** (Supabase → Authentication). Site URL `https://DOMAIN`; redirect URL
   `https://DOMAIN/**`. Email confirmation on, minimum password length 8, leaked-password check on.
   Google: add the live address to the Google client.
3. **Email.** Verify the domain with the email service (it gives DNS records), then enter its SMTP
   details in Supabase → Authentication → Emails. Raise the hourly email limit there. Supabase's
   own email is for testing and sends only a few messages an hour.
4. **API, worker and Redis.** Create a Render Blueprint from
   [`infra/production/render.yaml`](../../infra/production/render.yaml), with automatic syncing
   off. Render asks for these values, in its own page and nowhere else:

   | Name | Value |
   |---|---|
   | `DATABASE_URL` | from step 1 |
   | `AUTH_ISSUER` | `https://<project ref>.supabase.co/auth/v1` |
   | `AUTH_JWKS_URL` | the same, followed by `/.well-known/jwks.json` |
   | `AUTH_ADMIN_KEY` | the project's secret key, `sb_secret_…` |
   | `ALLOWED_ORIGINS` | `https://DOMAIN` |
   | `SENTRY_DSN` | from Sentry → project → Client keys |
   | `ADMIN_USER_IDS` | the owner's user ID, once they have signed up |

   The first release applies the database migrations by itself. If the worker starts before they
   are done it stops; release it again.
5. **Subjects and topics.** Once: on Render change the API's pre-deploy command to
   `/usr/local/bin/seed`, release, and change it back to `/usr/local/bin/migrate`. This loads
   exams, subjects and topics, and **no** sample questions.
6. **API address.** Add `api.DOMAIN` to `edumart-api` and its DNS record. Then
   `https://api.DOMAIN/readyz` answers `"status":"ok"`.
7. **Website.** A new Vercel project from this repository, root directory `web`, with
   `NEXT_PUBLIC_API_URL=https://api.DOMAIN`, `NEXT_PUBLIC_AUTH_URL` (as `AUTH_ISSUER`),
   `NEXT_PUBLIC_AUTH_ANON_KEY` (the *publishable* key) and `NEXT_PUBLIC_SITE_URL=https://DOMAIN`.
   Set its production branch to `production`, so that the website is released by hand too.
8. **Questions.** Sign in as admin, import, review and publish.
9. **Payments**, last. First run the whole list in [PAYMENTS.md](PAYMENTS.md) on staging with a test
   key. Then set `PAYSTACK_SECRET_KEY` (live) and `PAYMENT_CALLBACK_URL=https://DOMAIN/wallet/return`
   on **both** the API and the worker, set the live webhook in Paystack to
   `https://api.DOMAIN/v1/webhooks/paystack`, and buy ₦200 of points with a real card.

## Releasing

1. Merge to `main` and wait for CI. Staging updates by itself; look at the change there on a phone.
2. Render → `edumart-api` → Manual Deploy → latest commit. Migrations run first; if they fail, the
   old version stays up.
3. The same for `edumart-worker`.
4. Bring the `production` branch up to the same commit, which releases the website.
5. Look at `https://api.DOMAIN/readyz` and answer one question on the site.

**Going back.** Website: Vercel → Deployments → the previous one → Instant Rollback. API and
worker: Render → Events → the previous deploy → Rollback. A rollback does not undo a migration, and
after one that changed the database the older API reports "schema is at version…" and is not ready.
Then fix forward: a small correcting change is safer than undoing a migration on live data.

## Knowing when something is wrong

- **Uptime check**, every minute or so, on `https://api.DOMAIN/readyz` and `https://DOMAIN`, with
  messages to the owner's phone. `/readyz` also covers the database.
- **Error alerts** by email from Sentry. Everything the API and worker log as an error is sent, at
  most once per kind every five minutes, without the student's identity. The website's own errors
  are in Vercel → Logs; they do not raise an alert.
- **Once a day in the first weeks**: Admin → Payments for anything that needs a person, and
  Admin → Reports for questions students say are wrong.

| Alert | What it means | What to do |
|---|---|---|
| `payment flagged for an admin` | Money and records disagree, or a bank wants money back | Admin → Payments |
| `background job failed`, `reconcile_payments` | Paystack did not answer | It is tried again by itself. Look at Paystack's status page if it goes on |
| `rate limiter unavailable` | Redis is away; requests are not being limited | Check `edumart-redis` on Render. Students can carry on |
| `panic` | A bug | Send the alert to the developer |
| `/readyz` fails on `schema` | A release and its migration do not match | Release the API again |
| `/readyz` fails on `database` | The database is away or full | Supabase → Reports, and its status page |

## Backups

Supabase makes one each day and keeps seven. Up to a day of work can be lost. Paying for
point-in-time recovery (about 100 a month) brings that to minutes; reconsider it once many students pay.

**Restoring**

1. In the SQL Editor, save the list of deleted accounts. The backup does not have the latest, and
   people who deleted their account must stay deleted:

   ```sql
   SELECT string_agg(profile_id::text, ',') FROM deleted_accounts;
   ```

2. Suspend `edumart-api` and `edumart-worker` on Render.
3. Supabase → Database → Backups → Restore. Or restore to a new project, which keeps the damaged
   one to look at; then the sign-in settings and keys of steps 2 to 4 above must be entered again.
4. The password of `edumart_api` is not in the backup. Set it again:
   `ALTER ROLE edumart_api PASSWORD '…'`, the same as in `DATABASE_URL`.
5. Run [`after-restore.sql`](../../infra/production/after-restore.sql) with the list. It ends with two zeros.
6. Resume the API, then the worker. Payments made after the backup are not in the database:
   compare Paystack's list for that time with Admin → Payments and credit what is missing.

Steps 1 and 5 were rehearsed on a copy of the local database on 30 December 2026. Rehearse the
whole of it on the live project once, before the first student pays.

## Last look before telling anyone

- [ ] `/readyz` is ok, the uptime check has sent a test message, and a test error has reached Sentry
- [ ] No sample question can be found: Admin → Questions
- [ ] On a real phone, on mobile data: sign up, confirm the email, practise, sit a mock, install the
      app, download a set, answer it in flight mode, come back online
- [ ] Buy ₦200 of points and spend them; delete the test account
- [ ] The same on an older, cheap Android phone, and once with TalkBack on
- [ ] Restore rehearsed
- [ ] Privacy page shows the contact address

## Not tried yet

Written from Render's and Supabase's own documentation and checked against Render's published
file format, but it can only be proved on the real services: the pre-deploy command in our image,
which has no shell; the worker's start command; and the pool size during a release.
