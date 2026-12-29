# Staging

A hosted copy for trying the app on a real phone. Everything is on free plans.

| Part | Where | Notes |
|---|---|---|
| Web app | Vercel project `edumart-os` → https://edumart-os.vercel.app | Root directory `web`. `web/vercel.json` fixes the install and build commands, so overrides left in the project's settings are ignored. Deploys on every push to `main`; pull requests get a preview. |
| API | Render web service `edumart-api-staging` (Frankfurt) → https://edumart-api-staging.onrender.com | Built from `api/Dockerfile`. Deploys when `api/` changes on `main`. Sleeps after about 15 minutes idle; the first request then takes up to a minute. |
| Database and sign-in | Supabase project `edumart-staging` (London) | The API connects as its own role, `edumart_api`, through the session pooler. |

## Settings

**Vercel environment variables** (Production and Preview). All are public values.

| Name | Value |
|---|---|
| `NEXT_PUBLIC_API_URL` | `https://edumart-api-staging.onrender.com` |
| `NEXT_PUBLIC_AUTH_URL` | `https://vfhhfsdiaipmnkmnlgri.supabase.co/auth/v1` |
| `NEXT_PUBLIC_AUTH_ANON_KEY` | the project's publishable key (Supabase → Project Settings → API keys) |
| `NEXT_PUBLIC_SITE_URL` | `https://edumart-os.vercel.app` |

**Render environment variables**: `EDUMART_ENV=staging`, `DATABASE_URL` (secret, set in the
dashboard only), `AUTH_JWKS_URL`, `AUTH_ISSUER`, `AUTH_AUDIENCE=authenticated`,
`ALLOWED_ORIGINS=https://edumart-os.vercel.app`, `TRUST_PROXY=true`,
`CLIENT_IP_HEADER=CF-Connecting-IP`, `PREPARE_ON_START=true`,
`DB_MAX_CONNS=8`. There is no `REDIS_URL`: staging counts requests in memory.

`ADMIN_USER_IDS` (optional, set by the owner) names the first admins: a comma-separated list
of auth user IDs (Supabase → Authentication → Users → the user's UID), not emails. A listed
user becomes an admin the next time they sign in and can then give roles to others in the
admin panel.

`AUTH_ADMIN_KEY` (secret, set by the owner in the dashboard only) lets students delete their
accounts: the project's **secret** key, `sb_secret_…` (Supabase → Project Settings → API keys).
It can do anything to the project's users, so it goes nowhere but Render. Until it is set,
deleting an account answers 503 and removes nothing. Production will not start without it.

**Payments** are off on staging until the owner has a Paystack account: with no
`PAYSTACK_SECRET_KEY` the app runs, `GET /v1/pricing` says `purchasable: false`, a top-up
answers 503 and so does the webhook. To switch them on, set on Render (dashboard only, they
are secrets) `PAYSTACK_SECRET_KEY` to the **test** secret key (`sk_test_…`; staging refuses a
live key) and `PAYMENT_CALLBACK_URL=https://edumart-os.vercel.app/wallet/return`, then in
Paystack → Settings → API Keys & Webhooks set the test webhook URL to
`https://edumart-api-staging.onrender.com/v1/webhooks/paystack`. The steps and what to try
are in [PAYMENTS.md](PAYMENTS.md).

**Supabase**: Authentication → URL Configuration → Site URL `https://edumart-os.vercel.app`,
redirect URL `https://edumart-os.vercel.app/**`.

## How staging differs from production

- Migrations and seed data are applied when the API starts, not in a release step.
- Requests are counted in memory, not in Redis.
- The background worker does not run. For payments that means no reconciliation job: a
  missed webhook is made good when the student looks at the payment, or when an admin presses
  "check with Paystack"; unpaid payments are not marked abandoned.
- Supabase's built-in email sends only a few messages an hour.

Production refuses the first two by configuration. See decisions 45 and 46 in `DECISIONS.md`.

## Checking it

```bash
curl -s https://edumart-api-staging.onrender.com/readyz
```

```bash
curl -s https://edumart-api-staging.onrender.com/v1/exams
```
