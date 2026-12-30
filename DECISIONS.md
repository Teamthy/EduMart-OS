# Decisions

Each significant choice, with the reason. Newest phase last.

## Phase 0 — scope

1. **Fresh build; old code archived.** The repository was not empty. The earlier build (a
   different stack) moved to `legacy/edumart-os/` and does not run. Its last state on `main` is
   commit `59b6a3a`.
2. **The PRD wins over the build brief** where they differ.
3. **Sample questions for Yoruba, Igbo, Hausa, Edo, Efik, Ibibio and Arabic are English
   placeholders** (flagged `placeholder: true` in the seed files) until a subject expert writes them.
4. **Email and Google sign-in first.** Phone sign-in is built behind a switch
   (`NEXT_PUBLIC_PHONE_SIGN_IN`) and is off.
5. **No cloud resource is created without asking first.**
6. **Subject lists and exam formats are data and are unconfirmed.** Every `exam_configs` row
   carries `verified = false` and the app says so on the page.

## Phase 1 — foundation

### API
7. **`openapi.yaml` is the contract.** The Go server interface and the TypeScript client are both
   generated from it; CI fails if either is stale. Requests are validated against the spec at the
   edge, and tests validate every response against it.
8. **One error shape:** `{error: {code, message, requestId, fields}}`. `422 validation_failed` for
   well-formed requests that break a rule, `400 bad_request` for malformed ones.
9. **Auth: the API only verifies the token.** It accepts Supabase Auth tokens by JWKS (ES256/RS256)
   or shared secret (HS256, local stack). Roles are read from our database, never from the token,
   so nothing a user can put in their own token metadata grants access.
10. **Which routes need a token is derived from the spec**, so a route cannot be protected in the
    document and open in the code.
11. **Rate limiting is in Redis and fails open.** If Redis is down, students can still work; the
    failure is logged. Client IP comes from `X-Forwarded-For` only when `TRUST_PROXY=true`, and
    then only the last hop.
12. **Config from environment variables only**, validated at start-up; a production start with a
    missing issuer or a wildcard CORS origin refuses to boot.

### Data
13. **Postgres is the source of truth.** Redis holds only what can be lost (rate-limit counters,
    caches).
14. **Row level security is enabled on every table with no policies** — deny by default. The API
    connects as its own role (table owner). `migrate` sweeps for any table without RLS, including
    the migration tool's and job queue's own tables, and a test fails if one appears.
15. **Questions belong to a subject and topic**, with exam and year optional (set for past
    papers). One question can then serve both exams. This refines the Phase 0 wording.
16. **Every question must carry a source and a licence** (database `CHECK`), and a publishable
    question must have exactly one correct option (partial unique index).
17. **Money is stored in kobo as integers.** Timestamps are UTC.
18. **We store "under 18: yes/no", not a date of birth** — the least data that meets the
    parental-consent requirement.
19. **Seed data is idempotent** and keyed by stable external keys, so re-running never duplicates.
20. **Background jobs use River** (in Postgres, transactional with the data). The worker and
    migrations need a direct connection (`WORKER_DATABASE_URL`); the API may sit behind a
    transaction pooler with `default_query_exec_mode=exec`. *To verify in Phase 9.*

### Web
21. **The browser talks to the auth service only to sign in; all data comes from the Go API.**
    `@supabase/auth-js` alone is used (not the full Supabase client), so there is no path from the
    browser to the database.
22. **Public pages are server-rendered** (landing, exam, subject) for slow connections and search.
    Signed-in pages are client-rendered behind a session guard. The guard is navigation only; the
    API is what enforces access.
23. **System fonts, no web-font download**, to save data. All sizes are in `rem`, so the text-size
    setting scales the whole interface.
24. **Visual style** follows the mock-up supplied on 22 Dec 2026: soft pastel cards, large rounded
    corners, a dark floating tab bar. Tab labels stay visible (the mock-up is icon-only) because
    labelled tabs are easier for first-time users and screen readers. Card colours were chosen so
    dark text on them passes WCAG AAA.
25. **TypeScript is pinned to 5.x** because the API client generator does not yet run on 7.
26. **Signing out clears everything Edumart stored on the device**, for shared phones.

### Local stack and CI
27. **Local development runs the real auth service** (GoTrue, the same software hosted Supabase
    runs) plus Mailpit, so sign-up is tested end to end without a cloud account.
28. **Local database roles mirror production's separation:** the API role cannot read the auth
    schema.
29. **Integration tests use real Postgres and Redis containers**, and fail (not skip) if Docker
    is missing.

## Phase 2 — practice mode

30. **A practice set is frozen when it is built.** The questions, options, key and explanation
    are copied into the attempt's snapshot. Editing or retiring a question later cannot change a
    set in progress or a past result.
31. **Answer keys leave the API through one function.** The snapshot holds the keys; `view()` in
    the practice service copies a key and explanation out only for a question that has an
    answer recorded. The option type sent to clients has no field that could say "correct".
    Tests scan raw responses for key fields.
32. **The first answer to a practice question is final**, because the key is shown straight
    after it. Sending the same question again returns the stored result, so a retry on a bad
    connection is harmless and options cannot be probed one by one.
33. **A repeated "create set" request returns the same set** when it carries the same
    `clientRequestId` (unique per student in the database).
34. **Someone else's set looks exactly like a set that does not exist** (404), so ids cannot be
    used to discover other students' activity.
35. **Missed-questions bank:** a wrong answer adds the question; two correct answers in a row
    remove it; a wrong answer in between starts the count again.
36. **Guest trial:** one set of 10 questions, 24 hours, no personal data. The browser holds a
    random token for the tab's session; the database holds only its hash. Signing up in the
    same session moves the set into the new account and credits its answers to the student's
    history. A claimed token stops working.
37. **A student keeps at most five unfinished practice sets**; the oldest beyond that is closed.
38. **Question text is Markdown with LaTeX, and is never turned into HTML.** The web app parses a
    small subset (paragraphs, emphasis, lists, tables, formulas) into React elements. Formulas
    are typeset by KaTeX with `trust` off. A test typesets every formula in the seed data.
39. **KaTeX is downloaded only when a question contains a formula**, to keep the practice screen
    small on first load (143 kB of JavaScript before any formula).
40. **Each piece of text carries its own language and direction** (`lang`, `dir`), down to a
    single option, so Arabic options lay out right-to-left inside an English question.
41. **Images are served by the API at `/v1/media/{id}`.** Today the only images are original
    diagrams bundled with the seed data. Uploads and object storage arrive with the admin
    panel (Phase 5). Every image must have a text description.
42. **Daily usage is counted now but not limited.** The free daily limit (PRC-06) is enforced in
    Phase 6 with the plans.
43. **The practice screen has no tab bar**, and the student's text-size setting is remembered on
    the device so it applies there too.

## Phase order, revised 22 December 2026

After Phases 1 and 2 the order was changed, with the owner's agreement. What worked: small
stacked pull requests, CI on each one, end-to-end tests at phone sizes. What did not: there was
no hosted copy to open on a phone, the old Vercel project failed on every commit, and only
sample questions exist.

| # | Phase | Was |
|---|---|---|
| 1 | Foundation | 1 (done) |
| 2 | Practice mode | 2 (done) |
| 3 | Staging and design: hosted staging copy, the owner's mock-ups applied, request limit per student | new |
| 4 | Mock exam engine | 3 |
| 5 | Admin panel, import pipeline, review workflow | 5 |
| 6 | Past questions by year, dashboard, recommendations, question reporting | 4 |
| 7 | Payments, plans, usage limits, reconciliation | 6 |
| 8 | Install, offline downloads, sync | 7 |
| 9 | Hardening | 8 |
| 10 | Production launch: live environment, domain, backups, alerts | 9 (smaller) |
| 11 | Play Store app | 10 |

The admin panel moves ahead of past questions because past questions and realistic mocks need
real content, and import is the only way to bring it in. `docs/v1/PHASE_0_PLAN.md` keeps the
original numbering; this table is the current one.

44. **The request limit is counted per student, not per network address.** Students in a school
    or on a mobile carrier share an address. A signed-in student or a trial guest has their own
    allowance (`RATE_LIMIT_PER_MINUTE`). Requests with no credentials are limited per address.
    An address sending requests with credentials has a ceiling of 20 times the allowance, which
    stops a flood of made-up tokens.

45. **Staging runs on free plans**: Supabase project `edumart-staging` (London) for the database
    and sign-in, a free Render web service (Frankfurt) for the API, and the existing Vercel
    project for the web app. Free Render has no release step, no background worker and the
    workspace's one free Redis store is taken, so on staging only: the API applies migrations
    and seed data when it starts (`PREPARE_ON_START`), counts requests in memory when
    `REDIS_URL` is unset, and the worker does not run. All three are refused or absent in
    production, which keeps the migrate step, Redis and the worker.
46. **On Supabase the API has its own database role** (`edumart_api`) that owns the application
    tables. The Data API roles (`anon`, `authenticated`) have no rights on the `public` schema,
    and every table has row-level security with no policies, so the browser cannot read the
    database even with the project's public key.

47. **The look follows the owner's design canvas** (`docs/v1/design/`): its colours, type,
    radii and components. This replaces decision on system fonts: Montserrat (titles, numbers)
    and Inter (everything read) are bundled with the app and served from our own origin, with
    system fonts shown until they load. No request goes to a font service.
48. **Only screens the app has are restyled.** The canvas also shows features outside v1 or
    in later phases (search, streaks, plans, downloads, classes, and more). They are not drawn
    with placeholder data; each arrives with its phase.

49. **Mock exams run on the database's clock.** The deadline is set from it when the exam
    starts and never moved; every save and submit is compared with it. A save arriving more
    than 5 seconds after the deadline is refused and the exam is submitted with what was
    already saved, stamped at the deadline. The device's clock is only used to draw the
    countdown. An overdue exam is closed by whichever comes first: the student's next request
    or the worker's sweep (every minute).
50. **Mock exams are scored in Go from the keys frozen at the start.** No key, explanation or
    mark leaves the API while an exam is running; saves reply with a count and the time left.
    Answers can be changed or cleared until submission. Each save carries a version the device
    counts up and older versions are ignored, so retries and reordered requests are harmless;
    starting accepts a `clientRequestId` and submitting twice returns the same result.
51. **Two kinds of mock** (owner's choice): a full sitting where the exam's format is one
    sitting (UTME: the compulsory subject plus three, one clock, 400 marks), or one subject.
    A subject of a sitting-format exam gets its share of the sitting's time (40 of 180
    questions of 2 hours = 26 min 40 s). WASSCE is one subject per mock.
52. **A short bank gives a shortened mock** (owner's choice): the questions available are
    used and the clock shrinks in proportion, rounded up to the minute; the plan and result
    say it is shortened. Marks are scaled to the format's maximum (UTME: each subject out of
    100), which is an assumption until JAMB's method is known. Unanswered questions score
    nothing and are not added to the missed bank.
53. **The exam screen never ends an exam on the device's say-so.** The countdown is drawn from
    the server's clock (re-synced on every save). At zero the screen locks, sends what is
    unsent and re-reads the exam until the server has closed it; only if the server still
    shows time left does it unlock. Answers and the unsent queue are kept in the browser's
    storage, so a reload or a dropped connection loses nothing, and flags for review stay on
    the device.

54. **Staff are rows in `roles`, checked in the service layer on every admin call.** Three
    staff roles: `editor` (writes, edits drafts, imports), `reviewer` (publishes, sends back,
    corrects published questions, retires), `admin` (everything, plus staff and the audit
    log). Nothing in a token grants a role. One helper (`Admin.staff`) guards all sixteen
    `/v1/admin` operations, and a test walks every admin route in the contract to prove a
    student gets 403. Admin routes take a bearer token only: a guest trial token alone is
    refused with 401 before any role is looked at.
55. **Only a reviewer publishes, and not their own question; an admin may** (owner's
    choice). The audit log records the role that authorised each action: the narrowest one
    the person holds that allows it, so an admin publishing their own work is recorded as
    `admin`. A question must be complete (topic, explanation, source, licence, two or more
    options, exactly one correct) to enter review, to be published, and to stay published
    after a correction.
56. **The first admin comes from `ADMIN_USER_IDS`** (owner's choice; the owner sets it on
    staging). It lists auth user IDs, not emails: an email claim proves nothing where email
    confirmation is off. A listed user gets `admin` the next time they sign in; the grant is
    recorded once as `role.bootstrap` with the actor `system`. While an ID is listed its
    admin role cannot be removed in the panel (it would return at the next request); take
    it out of the variable first. A value that is not a UUID stops the API from starting.
57. **Every admin change writes its audit entry in the same transaction**, with the actor,
    the authorising role, before and after, and the request ID. The log has insert and list
    queries only. A reviewer's send-back note lives in that entry and is shown on the draft
    until the question moves on. Each question update also stores the previous full version
    (`question_revisions`).
58. **Options are edited in place, never deleted and recreated.** Attempts point at option
    rows, so an option a student has chosen cannot be removed (409); it can be reworded. The
    old correct flag is cleared before the new one is set, inside one transaction.
59. **Imports are a preview first, then one transaction.** The file (CSV or JSON, at most
    2 MB and 2000 questions) is parsed by a pure function, checked against the catalogue,
    and stored as a batch of rows marked valid, error or duplicate. A bad row never rejects
    the file; a file that cannot be read at all (wrong encoding, unknown or missing columns,
    too many rows) is refused whole with 422. Committing creates drafts written by the
    caller, keyed `import:<batch>:<row>` so a repeat does nothing. Only the uploader or an
    admin commits or discards. Choices made here: `topic` and `explanation` are required
    (review would send the row back without them); an empty `lang`/`dir` takes the
    subject's own rather than English, so an Arabic file need not repeat `ar`/`rtl` on every
    row; row numbers are the spreadsheet's (the first question is row 2); semicolon and tab
    separated files are accepted; rows with the same passage text in a subject share one
    passage. The import route alone accepts a body over 1 MB.
60. **A duplicate is the same subject and either the same normalised text or trigram
    similarity of 0.6 or more.** Against the bank both are checked, in every status. Within
    one file only exact repeats are caught: comparing every pair of 2000 rows for closeness
    is not worth its cost when the bank check catches the same row on the next upload.

61. **The admin area is its own part of the web app, at `/admin`, outside the student tabs.**
    It is laid out for a laptop (a side menu, the editor and its preview side by side) and
    still fits a 360 px phone: the menu becomes a top bar and every table scrolls inside its
    own box. It decides nothing: the menu and buttons follow the roles in `/v1/me` only to
    hide what would be refused, and every refusal shown is the API's own message. Pure logic
    (form ↔ API, file checks, role → menu and buttons) is in `web/lib/admin` with unit tests.
62. **Nothing a student downloads grew.** No student route imports admin code, and the admin
    area has its own dialog component: sharing the exam screen's made the bundler split it
    into a chunk every mock exam then fetched separately (148 → 149 kB).
63. **Staff are added by account ID, shown on every Profile page with a Copy button.** No
    email is stored, so the newcomer sends their ID to an admin. The same ID is what
    `ADMIN_USER_IDS` takes. The Admin link on Profile appears only for staff.
64. **The editor's preview is the student's own renderer** (`RichText`, KaTeX on demand, the
    question's `lang` and `dir`), drawn from the form as it is typed, with the key marked and
    the explanation shown. Source text is edited in a fixed-width face except right-to-left
    text, whose letters a fixed-width face would break apart.
65. **The editor checks only what the API's contract would refuse without a usable message**
    (an empty question, source or licence; a year that is not a year; a gap in the options).
    Whether a question is complete enough for review is asked of the API, and its answers are
    placed beside the fields, all of them when a field has several. An option box left empty
    is not sent. An option's own language or direction is kept on save but not editable yet.
66. **Submitting checks for duplicates first.** Unsaved changes are saved, the bank is asked,
    and if it finds likely duplicates the editor asks before sending the question on. The
    check needs a saved draft because the API compares stored text.
67. **The review queue is in the API's order (most recently changed first)**; the API has no
    oldest-first order. After Publish or Send back the next question in the queue opens.
68. **Unsaved work is protected on closing or reloading the tab and on following a link.**
    The browser's Back button inside the app is not held: the router offers no way to.
70. **The visitor home page follows the owner's design image, except where the design
    promises what is not built.** Section order, headings, layouts and colours are the
    design's. The copy differs in these places, on purpose: the hero line says "Works on
    low-end phones", not "Works offline"; the Past questions and Offline cards carry
    "Coming later" and their drawings are tagged "Example"; prices read "Price to be
    announced" and the paid plan buttons and "Tell us about your school" are disabled
    buttons tagged "Coming later" (there is nothing to buy and no address to write to);
    the Free plan lists what is free today, including mock exams "free for now", and no
    daily limit number; WAEC says "Objective questions by subject and topic" (no theory
    yet); step 1 says "JAMB or WAEC" because setup takes one exam; the questions keep the
    earlier honest answers. "Create account" stays in the header on phones only (the
    design shows "Sign in" alone; wide screens follow it and reach sign-up from "Start
    free"). Available exam cards are links to their subject lists.

## Phase 6 — dashboard (first part)

71. **The dashboard is one call, `GET /v1/me/progress`, built from running totals.** Accuracy,
    subjects and weak topics come from `topic_stats`, the streak from `daily_usage`, missed
    counts from `missed_questions`; all three are kept up to date as answers are marked, in
    practice and in mock exams alike. Nothing scans the answers table.
72. **A streak is days in a row with at least one answer, on the Lagos calendar, and it is
    alive until the end of the day after.** A run that reached yesterday still counts this
    morning, with "Keep it going today"; it is only lost once a whole day passes. "Today"
    comes from the database clock, the same one that wrote the days.
73. **A weak topic has three or more answers of which fewer than 60% were right**, and still
    has questions to practise. Up to five are shown, weakest first. Both numbers are constants
    in `service/progress.go`.
74. **The API chooses the one next step; the web app only words it.** The order: an exam on
    the clock, an unfinished practice set, a subject with five or more missed questions, the
    weakest topic, and otherwise one of the student's own subjects (the first never practised,
    else the one left longest). The rule is a pure function with its own tests.
75. **A suggestion starts the set directly** rather than opening the builder, with a request
    id so a retry returns the same set. If the set cannot be built the student lands on the
    builder for that subject, not on an error. Titles promise only what is certain: a missed
    set says how many questions it has, a weak topic is named without a number because its
    bank may hold fewer than ten.
76. **Home and Progress follow the owner's mock-ups** (`Main`, `EmptyHome`, `Progress`): the
    "Practise next" card, the week strip, the three tiles, accuracy bars and the weak-topic
    rows. Left out because they are not built: search, the Past questions and Library tiles,
    learning points and the recent-attempts table. "Attempts" counts finished practice sets
    and mock exams. Added: how many answers stand behind each figure, and mock scores.
77. **A claimed guest trial brings its days with it.** The trial's `daily_usage` rows move to
    the new account, so the streak starts on the day the student actually began.

## Phase 6 — question reporting

78. **A student can report only a question they were given.** The API checks the question was
    in one of their practice sets or mock exams; an id alone is refused as not found. Guests
    cannot report: there would be nobody to answer. The link sits under the explanation, in
    practice and in the mock review, never during a running exam.
79. **One open report per student per question, twenty open in all.** Reporting again while
    the first is waiting returns that report. The cap keeps one account from burying the
    queue; it lifts as reports are answered.
80. **Reviewers and admins answer; the answer is required and is written to the student.**
    Outcomes are "fixed" and "no change needed". A report is answered once and every answer
    is in the audit log (`report.resolve`). Answering does not edit the question: the
    reviewer changes or retires it first through the normal workflow, so that step stays
    reviewed and audited as before.
81. **The student reads the answer under Profile → Your reports.** No e-mail or push yet:
    the `reporter_notified_at` column stays unused until notifications are built.
82. **The queue shows waiting reports oldest first**, with how many open reports the same
    question has, so a question several students flag stands out.

## Phase 6 — past questions by year

83. **Past papers are a filter, not a separate bank.** A question carries its exam and year;
    the subject's catalogue entry lists the years that have published questions, newest
    first, and the practice builder offers them as "Past paper". Nothing is shown for a
    subject with no dated questions, which today is every subject: the seed is original
    work with no year, and real past papers wait on the licensing gate in the Phase 0 plan.
    The feature turns on by itself as staff publish or import questions with a year.
84. **A listed year can always be practised.** The list uses the same rule as the question
    picker (published, objective, this exam's paper or no exam), so a year is never offered
    with nothing behind it.
85. **Screens tolerate an answer without the list.** Public pages are cached, and the web
    app and the API deploy separately, so a subject answer from before this change is read
    as "no years" instead of failing.

## Phase 7 — payments, points and the free allowance

90. **Money is points, pay as you go** (owner's choice). A student tops up in naira through
    Paystack, is credited points, and spends them on what goes beyond the free allowance.
    There are no plans to buy and no subscriptions. The `plans` and `subscriptions` tables
    from migration 5 are left in place, unused; `payments.plan_id` is now optional.
91. **Every number is data, and was confirmed by the owner on 25 December 2026.** ₦1 = 1 point;
    top-ups of any whole naira from ₦200 to ₦20,000, with ₦200/₦500/₦1,000/₦2,000 offered
    as buttons; 20 free practice questions per Africa/Lagos day and one free mock exam ever;
    then 1 point per extra practice question, 20 points for a single-subject mock and 50 for
    a full sitting. All of it lives in the one row of the `pricing` table and none of it is
    a constant in code. Points never expire (owner's choice).
92. **The points a payment credits are fixed when it is opened** and stored on the payment,
    so changing the rate never alters a payment already under way.
93. **Spending needs an explicit flag (`usePoints: true`).** Without it the server never
    takes a point: a practice set is cut to the free questions left (and says so), or is
    refused with `daily_limit_reached`; a second mock exam is refused with
    `points_required`. Both refusals carry the cost and the balance so the screen can ask.
    Why: money must never be spent by accident. A retry, a stale tab, an old version of the
    app or a mis-tap would otherwise charge a student who believed the thing was free, and
    a student's trust in the balance is worth more than one saved tap.
94. **Too few points serves nothing and charges nothing** (`insufficient_points`): never a
    partly paid set.
95. **A charge is made in the transaction that creates what is paid for.** If the set or
    exam is not created, nothing is charged; the ledger also allows one charge per set or
    exam. Opening it again is free, and a repeated request (same `clientRequestId`) returns
    the first result and is charged once.
96. **A mock exam is charged when it starts and is not refunded** if it is abandoned, handed
    in early or auto-submitted. Mock questions do not count against the day's free practice
    questions; questions retried from the missed or saved bank do.
97. **One stored balance per person and an append-only ledger beside it.** Every change
    locks the wallet row, writes the ledger entry (with the balance it left) and the balance
    in one transaction. No query updates or deletes a ledger row. A balance cannot go below
    zero: the code refuses and a CHECK constraint does too. The tests assert after every
    scenario that each balance equals the sum of its entries.
98. **Staff are exempt** from the allowance and from charges, so they can try what they
    manage. **Guests** keep the one free trial set and cannot hold points.
99. **Payments are verified on the server, never from the client.** A webhook is accepted
    only if its HMAC-SHA512 signature over the exact bytes received matches; the body is not
    parsed before that. Even then the event is not believed: the server asks Paystack's
    verify endpoint, and credits only for `success`, in NGN, for exactly the kobo it asked
    for. A mismatch marks the payment failed and flags it for an admin.
100. **Each event is processed exactly once**: events are stored under a unique key
    (provider, event type and the provider's id) before anything is done, the payment row is
    locked while it is settled, and the ledger has a unique index on the payment for
    top-ups. The webhook, the student's status check, the reconciliation job and an admin's
    check all end in the same settle function.
101. **A reconciliation job** (worker, every 5 minutes) asks Paystack about payments pending
    for 10 minutes or more, and closes those still unpaid after 24 hours as abandoned. A
    payment closed that way and paid later is still honoured: the money is real. A failed
    payment is asked about for its first 24 hours too, since another card can be tried on the
    same checkout page. Nothing is closed when Paystack refuses our key: only its "no such
    transaction" counts as unpaid.
102. **When Paystack cannot be reached during a webhook, the answer is 503** and the event
    stays recorded but unprocessed, so Paystack retries it. The alternative, answering 200
    and relying on the job alone, would delay the points by up to ten minutes for nothing.
103. **The student's status check may ask Paystack**, at most once every 10 seconds per
    payment, so points appear even where no webhook arrives (and on staging, where the
    worker does not run). It grants nothing Paystack does not confirm.
104. **Idempotency by a client-chosen id** (`clientRequestId`, unique per student), the same
    way practice sets and mock exams already do it, not through the generic
    `idempotency_keys` table. The same id returns the same payment and never opens a second
    Paystack transaction; the same id with another amount is a 409. Separately, an
    unfinished top-up for the same amount opened in the last 30 minutes is handed back
    instead of opening another, and a student may have at most 5 unfinished payments.
105. **Checkout stores the payment first and calls Paystack second.** If Paystack fails, the
    row is deleted, so nothing blocks a retry. Paystack unreachable or erroring is a 503
    (`payments_unavailable`); Paystack refusing the request is a 502
    (`payment_provider_error`). Its own words are logged, not shown.
106. **With no key, payments are off, not broken**: prices are served with
    `purchasable: false`, a top-up and the webhook answer 503, and everything else works.
    A live key is refused outside production and a test key is refused in production, so
    test money and real money cannot be mixed up. The callback URL is required with a key.
107. **The key and card details are never logged or stored.** Logs carry references, statuses
    and error kinds only (a test reads a debug-level log buffer for the key, bearer headers,
    signatures, card authorisations, emails and checkout addresses). Before a provider
    answer or event is stored, the reusable card authorisation and the customer are removed.
108. **Refunds and disputes are flagged, not acted on.** The event marks the payment
    `needsReview`; no points are taken automatically, because the student may have spent
    them and a balance cannot go negative. An admin refunds in Paystack and debits what is
    left with an adjustment. The ledger kind `refund` exists for a later automatic flow and
    is not written today.
109. **Admins can adjust a wallet** by up to ±100,000 points with a required note; it is a
    ledger entry of kind `adjustment`, is written to the audit log, and is refused if it
    would take the balance below zero. Payment list, detail and "check with Paystack" are
    admin-only and audited. Staff are not shown a student's checkout address, and a student
    is not shown which admin adjusted their balance or the note.
110. **Limits of their own for the two payment routes**: opening a top-up is limited to 10 a
    minute per student, and the webhook to 600 a minute per sending address (far above what
    Paystack sends; it keeps a flood of forged events away from the signature check).
111. **`/v1/me` keeps `plan` and gains `wallet`.** `plan` is always the free plan and is
    described as legacy in the contract; it stays so that the deployed web app, which reads
    it, keeps working until its screens move to `wallet`. It can be removed once they have.
112. **A whole number of naira only.** Kobo amounts would add nothing for a student and
    invite rounding questions against the points rate.

### The screens

113. **The API is asked first, then the student.** Every start goes out without `usePoints`, and
    the price in the dialog is the one in the API's refusal. The one exception is a practice
    set when some free questions are left: the API would cut it without a word, so the app
    works the price out from the wallet and the prices, asks, and looks again just before
    paying. If the price moved, the student is asked again.
114. **One request id per attempt, kept until something changes.** The same choices (or the same
    amount) pressed again send the same id; another amount takes a new one. If the earlier
    payment turns out to be paid, the app says so and waits for another tap.
115. **The return page sits outside the signed-in area** so that a student whose sign-in ran out
    is told so and comes back to it. Signing in follows a `next` address only within this site.
116. **A spent entry is named with the help of the student's own list of mock exams**, because
    the ledger says which attempt was paid for but not what kind it was. Where that list does not
    reach back far enough the entry reads "Practice or mock exam".
117. **CI tests top-ups against a stand-in for Paystack**, added by a second compose file.
    A plain `docker compose up` still runs with payments off, as a server without a key does.
118. **The API never charges more than the button said.** With `usePoints` the app sends
    `maxPoints`, the price the student agreed to. If the cost has gone up since, nothing is
    created or charged and the student is asked again with the new price. A lower cost is
    simply charged.
119. **A payment to check is closed by a person, with a note** in the audit log. The request names
    the reason that was looked at, so something newer is not waved away, and the same mismatch
    seen again does not reopen it.
120. **An admin's adjustment carries a request id** kept in the ledger, so sending it again after
    a lost reply moves the points once.
121. **Offline practice opens after one top-up** (owner's choice, 25 December 2026), replacing
    "paid plan" in the brief and the designs. Staff may use it too. Points given by an admin do
    not open it, only a payment that went through.
122. **A download is an ordinary practice set with origin `offline`.** It uses the day's free
    questions, then points, by the same code and the same lock as a set built online. It lasts
    30 days, holds at most 500 questions, and offers a subject whole or one year's paper.
123. **`DownloadContent` is the only reply that holds answers not yet given.** It is refused
    while a mock exam is running, and mock exams cannot be taken offline.
124. **Results from a phone are marked on the server.** The phone sends the options chosen and
    when, never whether they were right. First answer stands, repeats change nothing, times are
    held between the download and now, and results are still taken after a download expires.
125. **Downloaded questions are encrypted on the phone with a key the browser will not reveal**
    (AES-GCM, one non-extractable key per set, in IndexedDB). This stops casual copying of the
    question bank from a phone's storage. It cannot stop a determined person who can already see
    the questions on screen. Answers given offline are stored beside it, unencrypted.
126. **Unsent answers outlive the questions.** When a set expires or is removed, its questions go
    at once and its unsent answers stay until the server has them. Expiry uses the latest time
    the phone has seen, so setting the clock back does not extend a download.
127. **Signing out clears offline sets from the phone.** It tries to send unsent answers first and
    warns if it cannot; the student can still sign out.
128. **Offline practice is opened from Practice and Profile, not from its own tab.** The design
    drawing has an Offline tab; the five tabs already in use were kept.
129. **The service worker saves only the offline page**, its files and the maths fonts, never an
    API reply. It is installed with the first downloaded set or when Edumart runs from the home
    screen, so other students spend no data on it. The build fails if it grows past 900 kB. It
    uses Workbox's precaching and routing modules, bundled by a small script, because Workbox's
    own build tool brings several hundred packages.
130. **The install invitation is shown once the student has answered questions, on the home
    screen only, and not again for 30 days after "Not now".** Profile always has the way to add it.

## Account basics

118. **A forgotten password is reset by an emailed link.** Sign-in links to "Forgot your
     password?"; the link in the email signs the browser in and lands on a page for the new
     password. The request answers the same whether or not the address has an account. The
     link works only in the browser that asked for it (the sign-in flow is PKCE), and the
     pages say so. Password fields have a Show / Hide button, and a sign-in refused for an
     unconfirmed address offers to send the confirmation email again.
131. **Rate limits follow the visitor's real address.** On Render the last entries of
    `X-Forwarded-For` are its own proxies, so `CLIENT_IP_HEADER=CF-Connecting-IP` names the
    header its edge always writes. A header with credentials raises the limit only on routes
    that check them.
132. **One address can open 40 guest trials a minute and 300 a day.** Each trial is a free set
    with answers, so this is what stops the bank being copied without an account. A class or a
    mobile network sharing one address should stay under it; signing up is never limited by it.
133. **The web app has a content security policy that allows inline scripts.** Next.js puts page
    data in them; the alternative makes every page render per request, which slow connections
    would pay for. Everything else is limited to our own site, API and sign-in service.
134. **A container with no `EDUMART_ENV` behaves as production**, and the example JWT secret is
    refused anywhere but development.
135. **While a student's mock exam runs, practice and past results are closed to them.** Practice
    marks one answer at a time from the same bank, so it would answer the exam's own questions.
    This covers new sets, sets already open, earlier results and downloads, until the last
    moment a save is accepted. Submitting the exam opens them again. A second account or a
    guest trial can still be used to look questions up; that cannot be fully prevented.
136. **The load target is 10 new full mocks a second on one 4-core machine**, 36,000 an hour, with
    every step under 200 ms at the 95th percentile. `load/` holds the test and its results. It
    is run by hand before an exam season, not in CI, where shared machines give no steady answer.
137. **Work that grows with the number of questions goes to the database in one statement.** Saving
    and marking a 180-question exam used to be hundreds of round trips, which a database in
    another building makes far slower than any local test shows.
138. **Accessibility is checked by machine on every screen, in CI**, against WCAG 2.2 A and AA.
    What a machine cannot judge (whether the wording helps, how it feels with TalkBack) still
    needs a person with a phone.
139. **The build fails if an exam screen, online or offline, needs over 150 KB of JavaScript.** Formula typesetting is
    left out of the count: it loads only when a question has a formula.
140. **A student deletes their own account in the app, at once and for good** (owner's choice). Unused
    points are lost; the screen says how many, and the server refuses if the number has changed.
    Payment records stay without their owner. So do reports about questions. Deleting is off
    where the server has no `AUTH_ADMIN_KEY`, because an account whose email address stayed
    behind would not be deleted; production will not start without it.
141. **The sign-in is deleted inside the same database transaction, last.** Either everything goes or
    nothing does, with no background job to finish a half-deleted account. A list of deleted
    account IDs stops a sign-in token that is still valid from bringing the account back.
142. **Staff cannot delete their own account while they hold a role.** An admin removes the role first,
    so the content team never loses someone unnoticed.

143. **Whatever is logged as an error raises an alert.** With `SENTRY_DSN` set, the log handler
    itself sends errors to Sentry, at most one for each message every five minutes, and leaves out
    who the student was. Before this only a crash in the API did; a background job that failed,
    payment checks included, was reported by the queue library as ordinary information. A payment
    put on the admins' list is now an error too, because money is waiting for a person.
144. **The live database starts with no sample questions.** `seed` loads the exams, subjects and
    topics there and nothing else; `SEED_SAMPLE_QUESTIONS=true` overrides that. Students who pay
    should not meet test questions.
145. **The API stays ready without Redis.** Redis only counts requests. While it is away requests
    are let through, an alert is raised, and `/readyz` reports the failed check but answers 200.
    The live host restarts what does not answer 200, which would make a Redis restart an outage.
146. **The live app is released by hand.** Staging follows `main`; `infra/production/render.yaml`
    does not. A release is started after staging has been looked at, applies migrations first, and
    stops there if they fail.

### Not yet decided / deferred
- A typed code in the reset email, so the link need not be opened in the same browser. It
  needs the hosted email template changed to include the code.
- Changing name, exam, subjects or password from Profile.
- Deleting a suspended account in the app (it has to be asked for).
- Sitting a whole past paper as a timed mock (today a year can be practised, not sat).
- Notifying a student when their report is answered (in-app inbox or e-mail).
- Hosting region (proposal: Frankfurt) — decided when the first cloud resource is requested.
- Admin follow-ups: question images and stand-alone passage editing (imports create passages; the
  editor can only pick an existing one by ID), theory and practical questions, a streaming upload
  for files beyond 2 MB, and whether re-running the seed should leave an edited sample question alone.
- Mock exams: showing the size of a sitting before it is planned.
- A limit on how long one database statement may run.
- Payments follow-ups: confirming every assumption about Paystack against a real test key
  (listed in `docs/v1/PAYMENTS.md`), a screen for changing prices, an automatic refund flow,
  receipts by e-mail, and removing the legacy `plan` from `/v1/me`.
- Brotli (the API gzips today), an OpenTelemetry endpoint (wired, off until configured).
- The wider roadmap in the "Full Project Conversation Record" (native Expo app, NECO, Post-UTME,
  classrooms, institutions, publications, rewards) is **not** in scope for v1 under the current
  brief. Nothing in the schema blocks it.
