# The admin area

The admin area is where the question bank is written, checked and published. It lives at
`/admin` in the web app. It is laid out for a laptop and also works on a phone.

Only staff can open it. Everyone else sees "You do not have access to this area". The web app
only hides what a person cannot use; every rule below is enforced by the API on each request.

## Who can do what

| | Editor | Reviewer | Admin |
|---|---|---|---|
| See the overview and every question | yes | yes | yes |
| Write a question, change a draft or a question in review | yes | no | yes |
| Send a draft for review | yes | no | yes |
| Import a file of questions | yes | no | yes |
| Publish a question someone else wrote | no | yes | yes |
| Publish a question they wrote themselves | no | no | yes |
| Send a question back with a note | no | yes | yes |
| Correct a published question, retire it, return a retired one to draft | no | yes | yes |
| Answer students' reports about questions | no | yes | yes |
| See payments and wallets, check a payment with Paystack, adjust points | no | no | yes |
| Give and take staff roles | no | no | yes |
| Read the audit log | no | no | yes |

A person can hold more than one role. Someone who is both editor and reviewer still cannot
publish their own question: a second person has to look at it. Only an admin may skip that.

## The first admin

No admin exists until one is named in the API's configuration.

1. The person creates an ordinary account and signs in.
2. They open **Profile** and copy their **Account ID**.
3. The owner sets `ADMIN_USER_IDS` on the API to that ID (several IDs are separated by commas)
   and restarts the API. On staging this is a Render environment variable; see
   [STAGING.md](STAGING.md). Emails are not accepted, only account IDs.
4. The next time that person opens the app they are an admin, and Profile shows an **Admin** link.

An admin named in `ADMIN_USER_IDS` cannot be removed in the admin area. Take the ID out of the
variable first.

For local development the same can be done straight in the database, from the repository root:

```sh
docker compose exec -T db psql -U postgres -d edumart \
  -c "INSERT INTO roles (profile_id, role) VALUES ('<account id>', 'admin') ON CONFLICT DO NOTHING"
```

## Adding staff

No email address is stored, so staff are found by account ID.

1. The new person signs up, opens **Profile**, and sends their **Account ID** to an admin.
2. The admin opens **Admin → Staff**, pastes the ID, ticks the roles and saves.
3. The person reloads the app. Profile now shows the **Admin** link.

The roles ticked are exactly the roles the person will hold; ticking none removes them from
staff. An admin cannot remove their own admin role, and the last admin cannot be removed.

## The life of a question

```
draft ──submit──▶ in review ──publish──▶ published ──retire──▶ retired
  ▲                   │                                           │
  └────send back──────┘                                           │
  ▲                                                               │
  └──────────────────────return to draft──────────────────────────┘
```

- **Draft.** Being written. It may be incomplete. Students never see it.
- **In review.** Waiting for a reviewer. To get here a question needs a topic, an explanation,
  a source, a licence, and two to five options with exactly one marked correct. If something is
  missing, the editor shows what, next to the field.
- **Published.** Students can be given it in practice and mock exams. A reviewer or admin can
  still correct it; it stays published.
- **Retired.** No longer given to students. Past results that used it are kept. It cannot be
  changed until it is returned to draft.

When a reviewer sends a question back they must say why. The note is shown at the top of the
draft until it is submitted again. Every saved change keeps the previous version, listed under
"Earlier versions".

### Writing a question

**Admin → Questions → New question.** The form is on the left and the student's view of the
question is drawn on the right as you type (below the form on a phone), with the same text
renderer the students get.

- Formulas are LaTeX between dollar signs: `$x^2$` inside a sentence, `$$\frac{a}{b}$$` on a line
  of its own. `**bold**`, `*italic*`, lists and tables also work.
- Choosing a subject sets its language and direction (Arabic is right to left). Change them only
  for a question that differs from its subject.
- Fill the options in order and mark one correct. An empty box is not an option.
- After the first save, **Likely duplicates** lists questions in the same subject with the same
  or very similar text. If there are any, submitting asks you to confirm.

### Past papers

Set **Exam** and **Year** on a question that comes from a past paper (the import file has
the same two columns). Once it is published, students see that year under **Past paper**
when they build a practice set for the subject. Only publish past-paper questions Edumart
has the right to use, and record the source and licence on each one.

### Reviewing

**Admin → Review queue** lists what is waiting. Open one to see it as a student will, with the
answer, the explanation, the source and licence, and any likely duplicates. **Publish** or
**Send back** moves you straight to the next question. **Skip** leaves it for later.

Several questions can be moved at once from **Questions**: tick them and choose an action. Each
is judged on its own, and any that could not be moved are listed with the reason.

### Reports from students

Under a question's explanation a student can tap **Report a problem** and say what is wrong:
the marked answer, an unclear question, a typing mistake, the explanation, or something else.

**Admin → Reports** lists the reports that are waiting, oldest first. The overview shows how
many there are. For each one:

1. Read the report and open the question.
2. If the student is right, correct the question (or retire it) in the usual way.
3. Press **Answer**, choose *it is fixed* or *the question is correct as it stands*, and write
   a short reply. The student reads it under **Profile → Your reports**, so write it to them.

A report is answered once and the answer is recorded in the audit log. Answering does not
change the question. A student can have twenty reports waiting at a time.

## Importing many questions

**Admin → Imports.** Download the template, fill it in a spreadsheet, save it as CSV (UTF-8) and
upload it. The format is described in full in [import/README.md](import/README.md).

1. **Check.** The file is read and every row is marked valid, error or duplicate. Nothing is
   added yet. A file over 2 MB, or one that cannot be read at all, is refused with the reason.
2. **Look.** The Errors tab says what is wrong in each row and in which column. The Duplicates
   tab shows the question each one repeats.
3. **Import.** Valid rows become drafts written by you. Rows with errors are left out;
   duplicates are left out unless you tick the box to include them.
4. **Review.** The drafts go through review like any other question.

A file can be imported once. Until then it can be discarded. Only the person who uploaded it, or
an admin, can import or discard it.

## The audit log

**Admin → Audit log** (admins only) lists every change made in the admin area: when, who, under
which role, and what was different afterwards. It can be filtered by the kind of thing, its ID,
or the account that made the change. Entries cannot be edited or deleted.

## Payments and wallets

Admins only. What to do about a missing top-up, a refund or a dispute is described in
[PAYMENTS.md](PAYMENTS.md).

- **Admin → Payments** lists top-ups, newest first. Filter by status, reference or the
  student's account ID, or tick **Only payments to check**. The overview says how many there are
  to check.
- **A payment** shows the amount, whether its points were added, why it needs a look, and the
  messages Paystack sent. **Check with Paystack again** asks Paystack now.
- **A wallet** opens from a payment, or by account ID at the top of the Payments page. It shows
  the balance and every change to it. To add points or take them away, give the number and the
  reason, and confirm. The student sees "Adjustment by Edumart", not the reason.
