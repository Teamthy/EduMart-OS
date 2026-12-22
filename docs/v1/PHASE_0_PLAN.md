# Edumart v1 — Phase 0 plan

Status: **awaiting approval**. No code has been written. Sources: the build brief and
`Edumart PRD and requirements` (22 Dec 2026). Where the two differ, the difference is listed in §2.

---

## 1. The repository is not empty — decision needed first

The brief says "from an empty repo". `Teamthy/EduMart-OS` already contains a large, working product
built to a different, broader PRD (`edumart-prd` in the repo root):

| | Existing repo ("Edumart OS") | This brief (v1) |
| --- | --- | --- |
| Layout | `apps/api`, `apps/web`, `apps/mobile`, `packages/*` | `/api`, `/web`, spec at `/api/openapi.yaml` |
| Scope | 134 routes: practice, mocks, **classrooms, institutions, live video classes, wallet credits, referrals and commission, digital library, proctored sittings** | Practice, mocks, past papers, dashboard, payments, offline, admin. Classrooms, live classes, teacher accounts are **non-goals** |
| Mobile | Separate Expo / React Native app | **No native codebase**; PWA + Trusted Web Activity |
| Database | SQLite and Postgres through one hand-written layer, `lib/pq`, custom migration runner (20 migrations) | Postgres only, `pgx` + `sqlc` + `goose` |
| Auth | Own accounts, passwords, refresh tokens, TOTP | Supabase Auth; Go only verifies the JWT |
| Jobs / cache | In-process sweeps; Redis not used | River workers; Redis for sessions, limits, cache |
| Hosting | Kubernetes manifests (never applied to a real cluster) | Render + Vercel + Supabase |
| Content | 6 subjects, no import pipeline | Every JAMB and WAEC subject, import pipeline |
| Offline | Cache-aware shell, no downloads or sync queue | Encrypted downloads and batched sync |

Almost every structural choice differs, and roughly half the existing code is for features v1 rules out.

**Recommendation: build v1 fresh at `/api` and `/web` in this repo, and keep the old code as reference.**

- Tag the current `main` as `edumart-os-archive`, then in Phase 1 move `apps/`, `packages/`, `infra/k8s`,
  `scripts/` and the old docs under `legacy/edumart-os/` and retire their CI jobs. Nothing is deleted.
- Port ideas that are already proven there rather than reinventing them: the deterministic versioned
  scoring and deadline rules, the immutable attempt snapshot, Paystack signature / amount / currency checks,
  the contrast and axe accessibility tests, the icon and splash generator.
- The alternative, retrofitting the old code, means replacing its store layer (50 files), its auth, its
  migrations and its mobile app while deleting half its features. That is slower and leaves a codebase
  shaped by a product you are no longer building.

I will not move or archive anything until you confirm this.

---

## 2. Requirements restated, and where the brief and the PRD differ

Edumart v1 is a mobile-first PWA (360 px first) for JAMB UTME and WAEC WASSCE candidates on low-end
Android phones, later wrapped as a Trusted Web Activity. A Go API owns all rules and is the only thing
that touches the database. v1 delivers: practice with instant explanations, timed CBT mocks scored on the
server, past papers by year, results and review, a dashboard, accounts with a guest trial, Paystack plans,
encrypted offline practice sets with sync, and admin and content tooling with a review workflow.

The PRD is a superset of the brief. I propose **treating the PRD as authoritative** and placing its extra
items in these phases. Tell me if any should be cut.

| PRD item not in the brief | Proposed phase |
| --- | --- |
| Separate **reviewer** role (CON-06: only a reviewer publishes) | 1 (roles), 5 (workflow) |
| Missed-questions bank (DIF-03), bookmarks (PRC-05), resume a set (PRC-04) | 2 |
| On-screen calculator (MCK-04), share result card (RES-05) | 3 |
| Readiness score, study plan, parent summary link, score trend (DIF-01/02/08, DSH-03) | 4 |
| Prescribed novel summary and questions (DIF-10), open coverage counts and request-a-subject (DIF-06) | 4 |
| Report follow-up notification (DIF-07), audit log (ADM-06), user management and metrics (ADM-03/05) | 5 |
| Device limit on paid accounts (ACC-06), expiry warning, receipts (PAY-06/07) | 6 |
| Data saver and data-used counter (DIF-05) | 7 |

The brief asks for "time per question" in results; the PRD only asks for total time. I will record time
per question.

---

## 3. Open questions

**Blocking Phase 1**

1. Fresh build with the old code archived (§1)? 
2. Is the PRD authoritative where it adds to the brief (§2)?
3. Confirm the subject lists in §4, in particular the WAEC trade subjects.
4. Seeding 10 original sample questions for every subject is about 1,000 questions. I can write them, but
   for Yoruba, Igbo, Hausa, Edo, Efik, Ibibio and Arabic I cannot vouch for quality: they would be
   clearly labelled placeholders that a native speaker must replace. Acceptable, or seed those subjects
   with English-language placeholder items that only exercise diacritics and right-to-left rendering?
5. Phone sign-up through Supabase Auth needs a paid SMS provider (Twilio, Termii, etc.), and SMS OTP to
   Nigerian numbers has a per-message cost and delivery risk. Which provider, or defer phone to email +
   Google at first?
6. Accounts needed before Phase 1 can be verified end to end: a Supabase project (staging), and later
   Render, Vercel, Paystack test keys, Sentry. Do you have them, or should I create them through the
   connected Supabase / Render / Vercel accounts when each phase needs them?

**Needed by the phase shown, not blocking now** (all stored as config, so defaults are safe to change)

| Question | Needed by | Placeholder I will use |
| --- | --- | --- |
| Free daily question limit | 6 | 20 |
| Monthly and exam-season prices | 6 | ₦1,500 and ₦5,000, test mode only |
| Active devices per paid account | 6 | 2 |
| Minimum published questions before a subject is listed | 4 | 3× one full mock for that subject |
| Which subjects launch first | 5 | The 10 most-taken UTME subjects |
| Refund policy and who handles support | 6 | Manual refund by admin |
| Targets for the success metrics | 8 | None; metrics only reported |
| Launch date and first exam cycle | 9 | None |
| Sources and terms for past questions | Launch gate | Seed data is original and labelled |
| AI tutor in v1? | — | Stays out |

---

## 4. Proposed subject lists (to confirm against the official syllabuses)

Subjects, topics and exam mappings are rows, not code. One canonical subject (e.g. Mathematics) is linked
to each exam it appears in, with that exam's own name, syllabus topics, question count and timing.

### 4.1 JAMB UTME — 25 subjects

Compulsory: **Use of English** (includes the prescribed novel).

Mathematics · Physics · Chemistry · Biology · Agricultural Science · Computer Studies · Physical and
Health Education · Economics · Commerce · Principles of Accounts · Government · History · Geography ·
Literature in English · Christian Religious Studies · Islamic Studies · Home Economics · Art (Fine Arts)
· Music · French · Arabic · Hausa · Igbo · Yoruba

Uncertain: public sources agree on 25 including Computer Studies and PHE, but I could not reach the
official JAMB notice. The prescribed novel changes; its title will be a config value.

### 4.2 WAEC WASSCE (Nigeria, school candidates) — about 76 subjects

| Group | Subjects |
| --- | --- |
| Core | English Language · General Mathematics · Civic Education |
| Science and mathematics | Further Mathematics · Physics · Chemistry · Biology · Agricultural Science · Health Education · Physical Education · Computer Studies · Geography |
| Humanities | Literature-in-English · Government · History · Economics · Christian Religious Studies · Islamic Studies · Visual Art · Music |
| Languages | French · Arabic · Hausa · Igbo · Yoruba · Edo · Efik · Ibibio |
| Business | Financial Accounting · Commerce · Office Practice · Insurance · Store Management |
| Technical | Technical Drawing · General Metalwork · Woodwork · Basic Electricity · Basic Electronics · Auto Mechanics · Building Construction |
| Home economics | Foods and Nutrition · Home Management · Clothing and Textiles |
| Trade (34) | Auto Body Repair and Spray Painting · Auto Electrical Work · Auto Mechanical Work · Auto Parts Merchandising · Air Conditioning and Refrigeration · Welding and Fabrication · Electrical Installation and Maintenance Work · Radio, TV and Electronics Work · Block Laying, Brick Laying and Concrete Work · Painting and Decorating · Plumbing and Pipe Fitting · Machine Woodworking · Carpentry and Joinery · Furniture Making · Upholstery · Catering Craft Practice · Garment Making · Dyeing and Bleaching · Printing Craft Practice · Cosmetology · Leather Goods Manufacturing and Repair · Photography · Mining · Tourism · Animal Husbandry · Fisheries · Marketing · Salesmanship · Data Processing · Book Keeping · Store Keeping · Stenography · GSM Maintenance and Repairs · Keyboarding |

Uncertain, and it matters:

- **The trade list is in flux.** Reports around the 2026 WASSCE say the new senior-secondary curriculum
  cut trade subjects from the old list of about 34 to six and renamed some. Reports conflict and WAEC has
  denied restricting subject choice. I need the official WAEC list for the cycle you are targeting.
- **New subjects** (Citizenship Education, Digital Technologies) are reported to start in 2028. The data
  model takes them as new rows.
- Past papers exist only for the old subject names, so retired subjects may still be worth listing.

### 4.3 Content handling by subject type

| Need | Subjects (examples) | Handling |
| --- | --- | --- |
| Formulas | Maths, Further Maths, Physics, Chemistry, Economics, Accounts | KaTeX, loaded only when a question contains maths |
| Diagrams, graphs, tables | Sciences, Geography, Technical Drawing | Images in Supabase Storage, sized variants, lazy-loaded; tables as sanitised HTML |
| Shared passages | English, Literature, languages, CRS/IS | `passages` row shared by several questions, shown once |
| Diacritics | Yoruba, Igbo, Hausa, French | UTF-8 NFC throughout, a font with full tone-mark coverage, tests with real strings |
| Right-to-left | Arabic, Islamic Studies | `lang` and `dir` per content block, so Arabic inside an English question renders correctly |
| Audio, image-heavy | Oral English, Music, Visual Art | Audio and image assets stored once and reused; audio excluded from data-saver preload |

---

## 5. Exam formats, and what I am unsure of

All formats live in `exam_configs` (versioned rows, admin-editable, snapshotted into each attempt).

| Format | Proposed value | Confidence |
| --- | --- | --- |
| JAMB structure | 4 subjects; Use of English 60 questions, three others 40 each; 180 questions; 120 minutes for the whole exam, one shared clock | High; verify against the current brochure |
| JAMB scoring | Each subject scaled to 100 (English: correct ÷ 60 × 100), total out of 400, no negative marking | **Assumption.** JAMB does not publish its exact scoring or any normalisation. The result will be labelled an estimate |
| JAMB subject choice | Any three subjects besides English; no check against a university course | Assumption. Course-based combination rules are out of scope unless you want them |
| WAEC objective papers | Per-subject question count and duration | **Low.** I found Biology 50 questions / 50 min and General Mathematics objective 1 h 30 min; sources conflict on English (1 h vs 1 h 30) and I have no confirmed counts for most subjects. I will seed values marked `unverified` and need the official timetable and a recent paper per subject |
| WAEC theory and practical | Shown with model answer and marking guide; student enters their own mark; not counted in the objective score | As specified |
| WAEC going computer-based | Reported from 2026 | Formats are config, so this is a data change; the WAEC mock screen reuses the CBT interface |

---

## 6. Architecture decisions to record in DECISIONS.md

| Topic | Decision | Why |
| --- | --- | --- |
| Source of truth for an exam in progress | **Postgres** holds the attempt, its deadline and every saved answer. Redis is a write-through cache and rate limiter only | "No answer is lost" must survive Redis being flushed or restarted |
| Timer | `deadline_at` fixed at start on the server; every write checks it; a River job submits overdue attempts | Refresh, clock changes and reconnects cannot add time |
| Answer secrecy | Separate sqlc queries and response types for "question for answering" and "question for review"; a test fails if any pre-submit response contains a key or explanation | Makes leaking answers a compile-time and test-time failure |
| Attempt snapshot | The drawn questions and the exam config version are frozen on the attempt | Later edits and format changes do not alter a past result, while CON-09 corrections are shown as an overlay in review |
| API contract | `/api/openapi.yaml` is hand-written; `oapi-codegen` generates Go server interfaces and types; `openapi-typescript` + `openapi-fetch` generate the web client; CI fails on a stale generated file | Neither side can drift |
| Errors | One envelope: `{ "error": { "code", "message", "fields", "request_id" } }` | Stable codes for the client |
| Pagination | Opaque cursor over `(created_at, id)` | Stable under inserts |
| Idempotency | `Idempotency-Key` header on attempt submit, sync and checkout, stored in Postgres with the response | Safe retries on a weak connection |
| Auth | Web uses `@supabase/auth-js` for sign-in only; API verifies the JWT against the project's JWKS and loads role and plan from `profiles` | Supabase never serves data to the client |
| RLS | Enabled with no policies on every table; API connects as its own role that bypasses RLS | Deny-by-default second layer |
| DB connections | API through Supabase's transaction pooler with a small pgx pool; **worker on a direct or session connection** | River needs `LISTEN/NOTIFY` and advisory locks, which transaction pooling breaks |
| Offline protection | Per-download AES-GCM key issued by the API, kept as a non-extractable WebCrypto key, with an expiry tied to the plan | **Honest limit:** this deters casual copying. A determined user with a paid account can still extract content; no browser-only scheme prevents that |
| Region | Supabase and Render in the same EU region (Frankfurt) | Neither has a Nigerian region; co-location keeps API-to-database latency low. Cross-border storage of personal data needs a lawful basis under the NDPA; this needs your legal review |
| Local stack | `docker compose up`: Postgres, Redis, Supabase Auth (GoTrue), Mailpit, API, worker, web | One command, real auth locally, no cloud account needed to develop |
| Go version | 1.27 (latest stable, already used in this repo) | |

---

## 7. Data model

All tables: `uuid` primary keys (v7), `created_at` / `updated_at`, foreign keys with explicit
`ON DELETE`, RLS enabled. Indexes are named where they drive a query.

**Syllabus**

- `exams` — code (`utme`, `wassce`), name, body, active.
- `subjects` — canonical subject, slug, default `lang` and `dir`.
- `exam_subjects` — exam ↔ subject, display name in that exam, compulsory flag, listed flag, sort order. Unique (exam, subject).
- `topics` — subject, parent topic (two levels), slug, name.
- `exam_subject_topics` — which topics are in each exam's syllabus, with weight for question selection.
- `exam_configs` — exam, optional exam_subject, version, question count, duration, scoring rules (JSONB), status (`unverified` / `confirmed`), effective dates. One active row per target.

**Content**

- `media_assets` — storage path, kind, bytes, checksum (unique: stored once, reused), alt text.
- `passages` — body, `lang`, `dir`, optional media, source.
- `questions` — exam_subject, topic, year, type (`objective` / `theory` / `practical`), stem, passage, media, difficulty, status (`draft` / `in_review` / `published` / `retired`), **source and licence note (NOT NULL)**, explanation, model answer and marking guide (theory), normalised text hash and trigram index for duplicate detection, `is_sample`, author and reviewer. Partial index on published rows by (exam_subject, topic, year).
- `options` — question, label A–E, body, `is_correct`. Unique (question, label); one correct option enforced.
- `question_revisions` — full copy on each change, who and when.
- `import_batches`, `import_rows` — file, status, counts, per-row parsed payload, errors, duplicate candidates.
- `question_reports` — question, reporter, reason, note, status, resolution, resolver; notification on resolve.
- `subject_requests` — requested subject or year, requester.
- `novels` — prescribed text per exam year, summary, linked topic.

**People and access**

- `profiles` — id = Supabase user id, first name, target exam, exam year, exam date, target score, subject combination, date-of-birth band (under 18 yes/no, not the date), consent timestamp, settings (font size, data saver), status.
- `roles` — profile ↔ role (`student`, `editor`, `reviewer`, `admin`).
- `devices` — profile, device id, last seen; enforces the active-device limit.
- `guest_sessions` — token hash, one practice attempt, claimed-by profile.
- `audit_log` — actor, action, entity, before / after, time. Append-only.

**Learning**

- `attempts` — profile or guest, kind (`practice` / `mock` / `past_paper`), mode (timed or not), exam config version, question snapshot (JSONB), `started_at`, `deadline_at`, `submitted_at`, status, score, scaled score, origin (`online` / `offline`), client attempt id (unique per profile, for sync dedupe).
- `attempt_subjects` — per-subject score within a mock.
- `attempt_answers` — attempt, question, selected option, correct (set at scoring or on practice reveal), time spent, answered_at, version. Unique (attempt, question).
- `bookmarks` — profile ↔ question.
- `missed_questions` — profile ↔ question, consecutive correct count, cleared at 2.
- `topic_stats` — profile, topic, attempted, correct, last practised. Maintained on scoring; drives weak topics, readiness and "practise next".
- `daily_usage` — profile or guest, date, questions served. Drives the free limit and the streak.
- `study_plans`, `study_plan_days` — exam date, target, per-day topic list, regenerated after each attempt.
- `share_links` — profile, kind (`parent_summary`), token hash, revoked_at.
- `downloads` — profile, exam_subject or year, bytes, key id, expires_at, revoked_at.

**Money**

- `plans` — code, name, price in kobo, duration, daily limit, device limit, active.
- `subscriptions` — profile, plan, status, starts / ends, source payment. One active per profile.
- `payments` — profile, plan, Paystack reference (unique), amount, currency, channel, status, raw verify payload.
- `payment_events` — provider event id (unique), type, payload, processed_at. This is the exactly-once ledger.
- `idempotency_keys` — key, profile, route, request hash, stored response, expiry.
- River's own tables for jobs.

Design notes: money is integer kobo; attempts are immutable after submission; correct answers live only in
`options.is_correct` and are read by two narrowly scoped queries; duplicate detection uses a hash for exact
matches and `pg_trgm` similarity for near matches.

---

## 8. API surface (`/v1`)

Public: `GET /healthz`, `GET /readyz`.

| Area | Endpoints |
| --- | --- |
| Catalogue (public, cached, ETag) | `GET /exams` · `GET /exams/{exam}/subjects` · `GET /exam-subjects/{id}` (coverage counts by year) · `GET /exam-subjects/{id}/topics` · `GET /exam-subjects/{id}/years` · `GET /exam-configs` · `GET /novels/current` · `POST /subject-requests` |
| Profile | `GET/PATCH /me` · `DELETE /me` · `GET /me/devices` · `DELETE /me/devices/{id}` · `POST /guest-sessions` · `POST /me/claim-guest` |
| Practice | `POST /practice-sets` · `GET /practice-sets/{id}` · `POST /practice-sets/{id}/answers` (returns correct option and explanation) · `POST /practice-sets/{id}/finish` |
| Mock exams | `POST /mock-exams` · `GET /mock-exams/{id}` (questions without keys, server time, deadline) · `PUT /mock-exams/{id}/answers/{questionId}` · `POST /mock-exams/{id}/submit` (idempotent) · `GET /mock-exams/current` |
| Past papers | `POST /past-papers` (exam_subject, year, timed or practice) |
| Results | `GET /attempts` (cursor) · `GET /attempts/{id}` · `GET /attempts/{id}/review` · `POST /attempts/{id}/self-marks` · `GET /attempts/{id}/share-card` |
| Study tools | `GET/PUT/DELETE /bookmarks/{questionId}` · `GET /bookmarks` · `GET /missed-questions` · `POST /questions/{id}/reports` · `GET /me/reports` |
| Dashboard | `GET /dashboard` · `GET /dashboard/weak-topics` · `GET /dashboard/trend` · `GET /dashboard/readiness` · `GET/PUT /study-plan` · `POST/GET/DELETE /share-links` · `GET /shared/{token}` (public) |
| Plans and payments | `GET /plans` · `GET /me/subscription` · `POST /checkout` (idempotent) · `GET /payments` · `GET /payments/{id}/receipt` · `POST /webhooks/paystack` |
| Offline | `GET /downloads/manifest` (sizes) · `POST /downloads` · `GET /downloads/{id}/content` · `GET /downloads` · `POST /sync/attempts` (batched, idempotent) |
| Admin (role-gated) | `/admin/questions` CRUD + `/transition` + `/duplicates` · `/admin/passages` · `/admin/media` · `/admin/imports` (upload, preview, commit, status) · `/admin/review-queue` · `/admin/reports` (+ resolve) · `/admin/exams`, `/subjects`, `/topics`, `/exam-configs` · `/admin/users` (+ role, suspend) · `/admin/plans` · `/admin/metrics` · `/admin/audit-log` |

Rate limits: sign-in-adjacent routes, answer writes, reports, checkout. Admin routes require a role in the
token-verified profile, checked in middleware and again in the service.

---

## 9. Folder structure

```
/api
  openapi.yaml               source of truth
  cmd/api  cmd/worker  cmd/seed
  internal/
    http/                    chi router, generated server interface, handlers, middleware
    service/                 use cases
    store/                   sqlc output + queries/*.sql
    auth/                    JWT verification, roles, plan loading
    exam/                    pure rules: selection, timing, scoring
    content/                 import parsers, duplicate detection, workflow
    payments/                Paystack client, webhook verification, reconciliation
    jobs/                    River workers
    config/                  environment parsing
    platform/                logging, tracing, Sentry, redis, postgres
  migrations/                goose
  seed/                      subjects, topics, configs, sample questions (data files)
  sqlc.yaml  Dockerfile
/web
  app/                       (public) landing, subjects, topics · (app) tabs · exam/ full screen · admin/
  components/  lib/api/ (generated)  lib/offline/  public/  e2e/ (Playwright)
/android                     Bubblewrap config (Phase 10)
/infra                       render.yaml, supabase config, k6 scripts
/docs                        this plan, runbooks
/legacy/edumart-os           the existing code, if you approve §1
docker-compose.yml  Makefile  README.md  DECISIONS.md  .github/workflows/ci.yml
```

---

## 10. What "done" means for each phase

Unchanged from the brief and the PRD's "done when" column. At the end of each phase I will run the full
test suite, report what passed and what did not, list anything unfinished, and stop for your go-ahead.

Risks I want on the record now:

- **Content rights** are a launch gate that engineering cannot close. Only original, labelled sample
  questions will be in the repository.
- **The bundle budget** (150 KB JavaScript on the exam screen) rules out loading KaTeX, the auth library
  or the admin code on that route; each is split out, and CI will measure the budget from Phase 3.
- **Play Store billing.** A TWA selling digital subscriptions through Paystack may conflict with Google
  Play's billing policy; this must be checked for Nigeria before Phase 10 and could change the Android
  purchase flow.
- **Sample content volume.** About 1,000 seed questions is a real cost in Phase 1–2 time; see question 4.
