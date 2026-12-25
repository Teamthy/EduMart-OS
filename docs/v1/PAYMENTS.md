# Payments and points

Edumart's money is **points**. A student tops up in naira through Paystack, is credited
points, and spends points on what goes beyond the free allowance. There are no plans and no
subscriptions.

Every number on this page is a **placeholder the owner has still to confirm**. They are data,
in the one row of the `pricing` table, and can be changed without new code.

| | Placeholder |
|---|---|
| Rate | ₦1 = 1 point |
| Top-up | any whole naira from ₦200 to ₦20,000; the screen offers ₦200, ₦500, ₦1,000, ₦2,000 |
| Free every day | 20 practice questions (the day is Nigeria's, midnight to midnight) |
| Free once | 1 mock exam |
| Practice question beyond the free ones | 1 point |
| Single-subject mock exam after the free one | 20 points |
| Full-sitting mock exam after the free one | 50 points |

Points never expire. Staff are not counted or charged. A guest keeps the one free trial set
and cannot hold points.

## How a top-up works

1. The app sends `POST /v1/payments` with `{amountNaira, clientRequestId}`. Nothing else is
   accepted: the limits, the rate, the points, the email and the status are the server's.
2. The server stores the payment as *pending* with the points it will credit, asks Paystack
   to open a transaction for naira × 100 kobo, and returns Paystack's checkout address.
3. The student pays on Paystack's page. Edumart never sees a card.
4. Paystack calls `POST /v1/webhooks/paystack`. The server checks the signature over the
   exact bytes it received, records the event, then **asks Paystack itself** whether that
   transaction was paid. Only if Paystack says `success`, in NGN, for exactly the amount the
   server asked for, are the points credited.
5. The app shows the result by reading `GET /v1/payments/{id}` (or
   `GET /v1/payments?reference=…` on the page Paystack sends the student back to).

Nothing the browser sends can credit points. Coming back from the checkout page proves
nothing; the status the app shows is the server's.

### Three ways a paid payment is noticed

| | When |
|---|---|
| The webhook | Seconds after paying. |
| The student's own status check | While a payment is pending, reading it makes the server ask Paystack, at most once every 10 seconds for each payment. |
| The reconciliation job | The worker asks Paystack about every payment pending for 10 minutes or more, every 5 minutes. This is what makes a missed webhook good. A payment still unpaid after 24 hours is closed as *abandoned*. |

All three end in the same function, which locks the payment, so a payment is credited once
however many of them arrive together. The ledger also refuses a second credit for the same
payment at the database level.

If Paystack cannot be reached when a webhook arrives, the event is kept and the webhook
answers 503 so that Paystack sends it again; the other two paths cover it too.

### What can go wrong, and what the server does

| | |
|---|---|
| The signature is missing or wrong | 401. Nothing is stored. |
| The same event arrives again | 200. Nothing changes. |
| Paystack says the amount or currency differs from what was asked | The payment is marked failed, no points are credited, and it is flagged for an admin (`needsReview`), because money has moved that does not match. |
| The event is for a reference that is not ours | 200. The event is recorded. Nothing else. |
| A refund or a dispute | The payment is flagged for an admin. **Points are not taken back automatically** (see below). |
| Paystack is down at checkout | 503 (`payments_unavailable`), or 502 (`payment_provider_error`) if it refused the request. No payment is left behind and the same request can be sent again. |
| A student pays a day late, after the payment was closed as abandoned | The money is real, so the points are credited. |

## The wallet

`GET /v1/me/wallet` gives the balance, the free questions left today, when they come back
and whether the free mock exam is still there. `GET /v1/me/wallet/entries` is the ledger.

The ledger (`wallet_entries`) is append-only: each row is a change (`topup`, `spend`,
`refund`, `adjustment`) with the balance it left. The service has no query that changes or
deletes a row. Every change locks the wallet, writes the entry and the new balance in one
transaction, and a balance can never go below zero: the code refuses, and so does the table.
The balance always equals the sum of the entries; the tests assert that after every scenario.

## Spending is never silent

Points are spent only when the request says `usePoints: true`, and never more than its
`maxPoints`: if the cost has gone up, the answer is `points_required` with the price now.

| Request | Without `usePoints` | With `usePoints` |
|---|---|---|
| Practice set, free questions cover it | served, free | served, free |
| Practice set, some free questions left | cut to the free ones, `shortenedByLimit: true` | served whole; 1 point for each question beyond the free ones |
| Practice set, no free questions left | 403 `daily_limit_reached` with `resetsAt`, `costPoints`, `balancePoints` | served; 1 point a question |
| Mock exam, the free one | started, free | started, free |
| Mock exam after the free one | 403 `points_required` with `costPoints`, `balancePoints` | started; 20 or 50 points |
| …and the wallet holds too little | | 403 `insufficient_points` with `costPoints` (needed) and `balancePoints`. Nothing is served, nothing is charged. |

`POST /v1/mock-exams/plan` reports `costPoints`, `balancePoints` and `freeMocksLeft`, and
`GET /v1/me/wallet` with `GET /v1/pricing` give the same for practice, so a screen can ask
before it charges. A set or exam says what it cost in `pointsCharged`.

- The charge is made in the same transaction that creates the set or the exam. If creation
  fails, nothing is charged.
- Opening a set or exam again costs nothing. A repeated request with the same
  `clientRequestId` returns the first result and is charged once.
- A mock exam is charged when it starts. Handing it in early, leaving it, or the clock
  running out brings nothing back.
- Questions retried from the missed or saved bank count like any others.
- Mock exam questions are not taken out of the day's 20 free practice questions.

## The screens

The app decides nothing about money. It shows what the API says and asks before spending.

| Where | What it does |
|---|---|
| **Points** (`/wallet`), from Profile and the desktop side menu | The balance, what is free today, what points buy, the top-up form, unfinished payments and the history. Every number is read from `/v1/pricing` and `/v1/me/wallet`. While `purchasable` is false it says "Top-ups are not open yet" and has no pay button. |
| **Your top-up** (`/wallet/return`), where Paystack sends the student | Finds the payment by its reference and shows the API's status. It looks again after 2, 3 and 5 seconds and then every 10, for about two minutes, and then says that the points will appear by themselves. Signed out, it offers to sign in and comes back. |
| **The points dialog**, on every way to start a set or a mock exam | The request goes first without `usePoints`. If the API answers with a price, the dialog states the cost, the balance and what would be left; "Use 10 points" sends the same request again with `usePoints`. With too few points there is no such button, only **Top up**. |
| **Practice builder** | If some free questions are left but fewer than asked for, the student chooses first: "Use the 4 free ones" or "All 10 for 6 points". |
| **Mock exam review** | The cost and the balance, or that this one is free, before **Start**. |
| **Admin → Payments** and a person's wallet | See "For admins" below. |

A double tap or a retry after a lost reply sends the same `clientRequestId`, so it never opens
a second payment, set or exam.

## Trying top-ups without Paystack

`web/e2e/paystack-stand-in.mjs` is a small stand-in for Paystack: it opens a transaction, draws
a checkout page with **Pay** and **Decline**, and answers the verify call. No money moves and
it sends no webhook, so points arrive through the status check. From the repository root:

```sh
docker compose -f docker-compose.yml -f docker-compose.payments.yml up --build
```

Or, with the API running outside Docker, start `node web/e2e/paystack-stand-in.mjs` and give
the API `PAYSTACK_SECRET_KEY=sk_test_local_stand_in`,
`PAYSTACK_BASE_URL=http://localhost:4010` and
`PAYMENT_CALLBACK_URL=http://localhost:3000/wallet/return`. The end-to-end tests in
`web/e2e/wallet.spec.ts` need one of the two; CI uses the first.

## Setting up Paystack (test mode)

Nothing here needs code. Payments stay off until the key is set.

1. Create a Paystack account. Stay in **Test mode** (the switch at the top of the dashboard).
2. Settings → API Keys & Webhooks. Copy the **Test Secret Key** (`sk_test_…`).
3. On the API host **and** the worker, set (as secrets, in the dashboard, never in a file):
   - `PAYSTACK_SECRET_KEY` = the test secret key
   - `PAYMENT_CALLBACK_URL` = the web app's return page, e.g. `https://<web app>/wallet/return`
4. In Paystack, on the same page, set **Test Webhook URL** to
   `https://<api host>/v1/webhooks/paystack`.
5. Restart the API. `GET /v1/pricing` now says `"purchasable": true`.
6. Try it: top up ₦200 with one of
   [Paystack's test cards](https://paystack.com/docs/payments/test-payments/). The wallet
   should show 200 points within a few seconds.

The server refuses to start with a live key (`sk_live_…`) anywhere but production, and with
a test key in production, so test money and real money cannot be mixed up. The secret key is
never sent to the browser and never logged; the public key is not used at all, because the
student pays on Paystack's own page.

Going live later is the same four steps with the live key and the live webhook URL, on
production.

## For admins

Admin role only; every action below is written to the audit log.

**"I paid and got no points."** Open **Admin → Payments**, find the payment by its reference or
the student's account ID, open it and press **Check with Paystack again**. The server asks Paystack and
applies the answer exactly as the job would. If Paystack says it was paid, the points arrive;
if not, nothing was paid and nothing changes. The detail view shows the events Paystack sent
and whether the points were credited.

**Payments to look at.** Tick **Only payments to check** (`needsReview`) to list payments where money
did not match, or that were refunded or disputed. The admin overview counts them.

**Refunds.** Refund the student in the Paystack dashboard. Paystack's refund event flags the
payment here; it does not touch the wallet. Then take the points back by hand:
open the student's wallet from the payment, choose **Take points away** and say why. A
balance cannot go below zero, so if the student has already spent some of the points, only
what is left can be taken; the request for more is refused and says what the wallet holds.

**Putting something right.** **Add points** in the same form gives points,
for example for a payment made outside Paystack. One adjustment is at most 100,000 points
either way, and the note is required: it is kept in the ledger and in the audit log.

A wallet shows the balance and its ledger, with who adjusted it and why. It opens from a
payment, or by account ID at the top of **Admin → Payments**. If no answer comes back after an
adjustment, press the button again: the browser sends the same `clientRequestId`, and the
change is made once.

**Done with a payment.** Open it and press **Mark as dealt with**, saying what was done. It leaves
the list; no money or points move. Only something new, such as a dispute, brings it back.

## Changing a price

Change the row in `pricing`. There is no screen for it yet. A change applies to what happens
next: a payment already opened credits the points it promised when it was opened.

## What is assumed about Paystack

Built and tested against a stand-in, because there is no Paystack account yet. These are
taken from Paystack's documentation and must be confirmed with a real test key:

- Requests carry `Authorization: Bearer <secret key>`.
- `POST /transaction/initialize` takes `email`, `amount` (kobo), `currency`, `reference`,
  `callback_url`, `metadata`, and answers `{status, message, data: {authorization_url,
  access_code, reference}}`. A reference used before is refused.
- `GET /transaction/verify/{reference}` answers `data.status` (`success`, `failed`,
  `abandoned`, …), `data.amount` as a whole number of kobo, `data.currency`, `data.channel`,
  `data.gateway_response`, `data.paid_at`, `data.reference`. An unknown reference is a 4xx
  with `status: false`.
- The webhook carries `x-paystack-signature`: the HMAC-SHA512 of the raw body with the secret
  key, in hex.
- Events look like `{event, data: {id, reference, …}}`; a refund names the transaction in
  `data.transaction_reference` and a dispute in `data.transaction.reference`. The events
  acted on are `charge.success`, `refund.*` and `charge.dispute.*`.
- Paystack sends an event again when the answer is not 200.
- After paying, the student is sent to the callback URL with `?reference=…&trxref=…`.
