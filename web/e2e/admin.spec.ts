import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { accountId, answer, giveRoles, signIn, signOut, signUpStudent } from "./helpers";

const API = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";
const NEEDS_DB = "Needs docker to reach the stack's database (docker compose service `db`, or container edumart-db-1) to give an account its first staff role.";
const template = readFileSync(fileURLToPath(new URL("../public/import/questions-template.csv", import.meta.url)), "utf8");

// These tests sign several accounts in and out and walk the whole review workflow.
test.describe.configure({ timeout: 120_000 });

/**
 * Text no other question shares. The bank marks close matches as duplicates (60% similar or
 * more), so a question written by a test is mostly random letters.
 */
function unique(): string {
  const word = () => Math.random().toString(36).slice(2, 10);
  return Array.from({ length: 6 }, word).join(" ");
}

/**
 * The page is exactly as wide as the screen. A phone browser widens its layout to fit content
 * that sticks out, so the page's width is compared with the screen's, not with itself.
 */
async function noSidewaysScroll(page: Page) {
  const screen = page.viewportSize()!.width;
  expect(await page.evaluate(() => Math.max(document.documentElement.scrollWidth, window.innerWidth))).toBe(screen);
}

const status = (page: Page) => page.getByRole("main").getByTestId("status").first();
const adminNav = (page: Page) => page.getByRole("navigation", { name: "Admin" });

/** Fills the editor with a complete Geography question whose text holds a formula. */
async function writeQuestion(page: Page, token: string) {
  await page.goto("/admin/questions/new");
  await page.getByLabel("Subject").selectOption("geography");
  await expect(page.getByLabel("Topic").locator("option", { hasText: "Map Reading and Interpretation" })).toBeAttached();
  await page.getByLabel("Topic").selectOption({ label: "Map Reading and Interpretation" });
  await page.getByLabel("Question", { exact: true }).fill(`${token} A map has the scale $\\frac{1}{50000}$. What is $2 \\text{ cm}$ on it?`);
  await page.getByLabel("Option A").fill("$0.5 \\text{ km}$");
  await page.getByLabel("Option B").fill("$1 \\text{ km}$");
  await page.getByLabel("Option C").fill("$2 \\text{ km}$");
  await page.getByLabel("Option D").fill("$10 \\text{ km}$");
  await page.getByRole("radio", { name: "Correct answer is B" }).check();
  await page.getByLabel("Explanation").fill("One centimetre stands for $50000 \\text{ cm}$, which is half a kilometre.");
  await page.getByLabel("Source").fill("Written for the end-to-end tests");
  await page.getByLabel("Licence").fill("Original work");
}

/** Saves a new question and returns its id. */
async function saveDraft(page: Page): Promise<string> {
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page).toHaveURL(/\/admin\/questions\/[0-9a-f-]{36}$/);
  await expect(status(page)).toHaveAttribute("data-status", "draft");
  return page.url().split("/").pop()!;
}

/** Sends the open question for review, going past the duplicate warning if the bank raises one. */
async function submitForReview(page: Page) {
  await page.getByRole("button", { name: /submit for review$/i }).click();
  const warning = page.getByRole("dialog", { name: "This may be a duplicate" });
  await expect(status(page).and(page.locator('[data-status="in_review"]')).or(warning)).toBeVisible();
  if (await warning.isVisible()) await warning.getByRole("button", { name: "Submit anyway" }).click();
  await expect(status(page)).toHaveAttribute("data-status", "in_review");
}

async function retire(page: Page, id: string) {
  await page.goto(`/admin/questions/${id}`);
  await page.getByRole("button", { name: "Retire" }).click();
  await page.getByRole("dialog", { name: "Retire this question?" }).getByRole("button", { name: "Retire" }).click();
  await expect(status(page)).toHaveAttribute("data-status", "retired");
}

test("a student who opens the admin area is told they have no access and sees none of it", async ({ page }, info) => {
  await signUpStudent(page, `adm-none-${info.project.name}`);

  // The Profile page shows the account ID for joining the team, and no way into the admin area.
  await page.goto("/profile");
  await expect(page.getByTestId("account-id")).toHaveText(/^[0-9a-f-]{36}$/);
  await expect(page.getByText("Give this ID to an admin if you are joining the content team")).toBeVisible();
  await expect(page.getByRole("link", { name: "Admin" })).toHaveCount(0);
  await noSidewaysScroll(page);

  for (const path of ["/admin", "/admin/questions", "/admin/staff", "/admin/audit"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: "You do not have access to this area" })).toBeVisible();
    await expect(adminNav(page)).toHaveCount(0);
    await expect(page.getByRole("main").getByRole("link")).toHaveCount(1);
    await expect(page.getByRole("link", { name: "Go to the home page" })).toHaveAttribute("href", "/home");
  }
  // The page only hides things; the API is what refuses a student.
  const accessToken = await page.evaluate(() => JSON.parse(window.localStorage.getItem("edumart-auth") ?? "{}").access_token as string);
  const reply = await page.request.get(`${API}/v1/admin/overview`, { headers: { Authorization: `Bearer ${accessToken}` } });
  expect(reply.status()).toBe(403);
});

test("an admin writes a question with a formula, publishes it, a student is given it, and the audit log shows the publish", async ({ page }, info) => {
  const adminEmail = await signUpStudent(page, `adm-admin-${info.project.name}`, "Ada");
  const adminId = await accountId(page);
  test.skip(!giveRoles(adminId, "admin"), NEEDS_DB);

  // Staff get a link from their Profile page; an admin sees every section.
  await page.goto("/profile");
  await page.getByRole("link", { name: "Admin" }).click();
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
  await expect(adminNav(page).getByRole("link")).toHaveText(["Back to the app", "Overview", "Questions", "Review queue", "Reports", "Imports", "Payments", "Staff", "Audit log"]);
  await expect(page.getByTestId("staff-identity-phone")).toContainText("Ada · Admin");
  await expect(page.getByTestId("counts")).toContainText("Waiting for review");
  await expect(page.getByTestId("coverage").getByRole("row").nth(1)).toContainText(/\d+%/);
  await expect(page.getByTestId("coverage").getByText("Shortened mocks").first()).toBeVisible();
  await noSidewaysScroll(page);

  // The editor draws the formula as the student will see it, while it is typed.
  const token = unique();
  await writeQuestion(page, token);
  const preview = page.getByTestId("preview");
  await expect(preview.getByTestId("preview-stem")).toContainText(token);
  await expect(preview.getByTestId("preview-stem").locator(".katex").first()).toBeVisible();
  // Typeset, not left as source (the fallback shows the source in a <code>).
  await expect(preview.getByTestId("preview-stem").locator(".katex-html").first()).toBeVisible();
  await expect(preview.getByTestId("preview-stem").locator("code")).toHaveCount(0);
  await expect(preview.getByTestId("preview-options").getByRole("listitem")).toHaveCount(4);
  await expect(preview.getByTestId("preview-options").getByRole("listitem").nth(1)).toContainText("✓ Correct answer");
  await expect(preview.getByTestId("preview-explanation").locator(".katex").first()).toBeVisible();
  await expect(page.getByTestId("unsaved")).toBeVisible();
  await noSidewaysScroll(page);

  // Save, submit, and (as an admin) publish their own question.
  const id = await saveDraft(page);
  await expect(page.getByTestId("question-meta")).toContainText("Written by Ada");
  await submitForReview(page);
  await page.getByRole("button", { name: "Publish" }).click();
  await expect(status(page)).toHaveAttribute("data-status", "published");
  await expect(page.getByTestId("question-meta")).toContainText("Published by Ada");
  await expect(page.getByTestId("banner")).toContainText("Published");

  // The list finds it by its text and shows its status.
  await page.goto("/admin/questions");
  await page.getByLabel("Search the text").fill(token.split(" ")[0]!);
  const rows = page.getByTestId("question-row");
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText("Geography");
  await expect(rows.first().getByTestId("status")).toHaveAttribute("data-status", "published");
  await noSidewaysScroll(page);

  // The audit log has the publish, under the admin role, with what changed.
  await page.goto("/admin/audit");
  await page.getByLabel("ID of the thing").fill(id);
  await page.getByRole("button", { name: "Filter" }).click();
  const entries = page.getByTestId("audit-row");
  await expect(entries).toHaveCount(3);
  await expect(entries.first()).toContainText("question.transition");
  await expect(entries.first()).toContainText("in_review → published");
  await expect(entries.first()).toContainText("Ada");
  await expect(entries.first()).toContainText("admin");
  await expect(entries.last()).toContainText("question.create");
  await entries.first().getByRole("button", { name: "Changes" }).click();
  await expect(page.getByTestId("audit-changes")).toContainText("status");
  await expect(page.getByTestId("audit-changes")).toContainText("published");
  await noSidewaysScroll(page);

  // A student practising that topic is given the question, formula typeset.
  await signOut(page);
  await signUpStudent(page, `adm-student-${info.project.name}`);
  await page.goto("/practice?subject=geography");
  await page.getByLabel(/Map Reading and Interpretation/i).check();
  await page.getByRole("button", { name: "20", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  const total = Number((await page.getByRole("heading", { name: /Question 1 of/ }).innerText()).split(" of ")[1]);
  let found = false;
  for (let i = 1; i <= total && !found; i++) {
    await expect(page.getByRole("heading", { name: `Question ${i} of ${total}` })).toBeVisible();
    if ((await page.getByTestId("stem").innerText()).includes(token)) {
      found = true;
      await expect(page.getByTestId("stem").locator(".katex").first()).toBeVisible();
      // B is the key the admin set.
      expect(await answer(page, "B")).toBe(true);
      await expect(page.getByTestId("feedback")).toContainText("half a kilometre");
    } else {
      await answer(page, "A");
      if (i < total) await page.getByRole("button", { name: "Next question" }).click();
    }
  }
  expect(found, "the published question was in the student's practice set").toBe(true);

  // Retired again, so the topic's bank is left as it was found.
  await signOut(page);
  await signIn(page, adminEmail);
  await retire(page, id);
});

test("an editor cannot publish; a reviewer sends the question back with a note, then publishes the corrected one", async ({ page }, info) => {
  const reviewerEmail = await signUpStudent(page, `adm-reviewer-${info.project.name}`, "Rita");
  const reviewerId = await accountId(page);
  test.skip(!giveRoles(reviewerId, "reviewer"), NEEDS_DB);
  await signOut(page);
  const editorEmail = await signUpStudent(page, `adm-editor-${info.project.name}`, "Efe");
  giveRoles(await accountId(page), "editor");

  // An editor's admin area has no review queue, staff or audit log.
  await page.goto("/admin");
  await expect(adminNav(page).getByRole("link")).toHaveText(["Back to the app", "Overview", "Questions", "Imports"]);
  await expect(page.getByTestId("reviewable")).toHaveCount(0);
  await page.goto("/admin/review");
  await expect(page.getByRole("heading", { name: "You do not have access to this section" })).toBeVisible();

  // The editor writes and submits. Nothing offers to publish, and the API refuses if asked.
  const token = unique();
  await writeQuestion(page, token);
  const id = await saveDraft(page);
  await submitForReview(page);
  await expect(page.getByRole("button", { name: "Publish" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Send back" })).toHaveCount(0);
  const accessToken = await page.evaluate(() => JSON.parse(window.localStorage.getItem("edumart-auth") ?? "{}").access_token as string);
  const forced = await page.request.post(`${API}/v1/admin/questions/${id}/transition`, { headers: { Authorization: `Bearer ${accessToken}` }, data: { to: "published" } });
  expect(forced.status()).toBe(403);

  // The reviewer finds it in the queue, reads it as a student would, and sends it back.
  await signOut(page);
  await signIn(page, reviewerEmail);
  await page.goto("/admin");
  await expect(adminNav(page).getByRole("link")).toHaveText(["Back to the app", "Overview", "Questions", "Review queue", "Reports"]);
  await page.goto("/admin/review");
  await page.getByTestId("queue").getByRole("link", { name: new RegExp(token.split(" ")[0]!) }).click();
  await expect(page).toHaveURL(new RegExp(`/admin/review/${id}$`));
  await expect(page.getByTestId("preview-stem").locator(".katex").first()).toBeVisible();
  await expect(page.getByTestId("preview-options").getByRole("listitem").nth(1)).toContainText("✓ Correct answer");
  await expect(page.getByTestId("preview-explanation")).toContainText("half a kilometre");
  await expect(page.getByRole("main")).toContainText("Written for the end-to-end tests");
  await expect(page.getByRole("main")).toContainText("Original work");
  await expect(page.getByRole("heading", { name: "Likely duplicates" })).toBeVisible();
  await noSidewaysScroll(page);

  await page.getByRole("button", { name: "Send back" }).click();
  const dialog = page.getByRole("dialog", { name: "Send this question back?" });
  await dialog.getByRole("button", { name: "Send back" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Say what needs to change.");
  await dialog.getByLabel("What needs to change?").fill("The explanation should show the working.");
  await dialog.getByRole("button", { name: "Send back" }).click();
  // After a decision the reviewer is moved on: to the next question, or back to the queue.
  await expect(page).not.toHaveURL(new RegExp(id));
  await expect(page).toHaveURL(/\/admin\/review(\/[0-9a-f-]{36})?$/);

  // The editor sees the note on the draft, corrects it and submits again.
  await signOut(page);
  await signIn(page, editorEmail);
  await page.goto("/admin/questions?mine=1&status=draft");
  await page.getByTestId("questions").getByRole("link", { name: new RegExp(token.split(" ")[0]!) }).click();
  await expect(status(page)).toHaveAttribute("data-status", "draft");
  await expect(page.getByTestId("review-note")).toContainText("Sent back by Rita");
  await expect(page.getByTestId("review-note")).toContainText("The explanation should show the working.");
  await page.getByLabel("Explanation").fill("$2 \\times 50000 = 100000 \\text{ cm}$, and $100000 \\text{ cm} = 1 \\text{ km}$.");
  await submitForReview(page);
  await expect(page.getByTestId("review-note")).toHaveCount(0);
  await expect(page.getByTestId("revisions").getByRole("listitem")).toHaveText([/Changed by Efe/]);

  // The reviewer publishes it.
  await signOut(page);
  await signIn(page, reviewerEmail);
  await page.goto(`/admin/review/${id}`);
  await expect(page.getByTestId("preview-explanation")).toContainText("100000");
  await page.getByRole("button", { name: "Publish" }).click();
  await expect(page).not.toHaveURL(new RegExp(id));
  await page.goto(`/admin/questions/${id}`);
  await expect(status(page)).toHaveAttribute("data-status", "published");
  await expect(page.getByTestId("question-meta")).toContainText("Written by Efe · Published by Rita");

  await retire(page, id);
});

test("an editor imports a file: the bad row is explained, the good rows become drafts, and it cannot be imported twice", async ({ page }, info) => {
  await signUpStudent(page, `adm-import-${info.project.name}`, "Imade");
  test.skip(!giveRoles(await accountId(page), "editor"), NEEDS_DB);
  await page.goto("/admin/imports");
  await expect(page.getByRole("link", { name: "Download the template" })).toHaveAttribute("href", "/import/questions-template.csv");
  await page.getByText("How to prepare the file").click();
  await expect(page.getByTestId("import-guide")).toContainText("option_a, option_b");
  await noSidewaysScroll(page);
  const file = page.getByLabel("Questions file");
  const problem = page.getByTestId("import-problem");

  // Refused in the browser: the wrong kind of file, and one over 2 MB.
  await file.setInputFiles({ name: "questions.xlsx", mimeType: "application/octet-stream", buffer: Buffer.from("x") });
  await expect(problem).toContainText("Choose a .csv or .json file");
  await file.setInputFiles({ name: "big.csv", mimeType: "text/csv", buffer: Buffer.alloc(2 * 1024 * 1024 + 1, "a") });
  await expect(problem).toContainText("The limit is 2 MB");
  await expect(page.getByRole("button", { name: "Check this file" })).toBeDisabled();

  // Refused by the API as a whole: a header it does not know.
  await file.setInputFiles({ name: "typo.csv", mimeType: "text/csv", buffer: Buffer.from("subject,topik,stem\nmathematics,algebra,What?\n") });
  await page.getByRole("button", { name: "Check this file" }).click();
  await expect(problem).toContainText("The file could not be imported.");
  await expect(problem).toContainText('"topik"');

  // The template, one row that is wrong in several ways, and one row no other run has made.
  const token = unique();
  const header = template.split("\n")[0]!.split(",");
  const row = (cells: Record<string, string>) => header.map((h) => cells[h] ?? "").join(",");
  const bad = row({ subject: "mathematics", topic: "no-such-topic", year: "1800", stem: "A row with mistakes", option_a: "only one", answer: "Z", difficulty: "9" });
  const good = row({ subject: "geography", topic: "map-reading", stem: `${token} what is $x^2$ when $x = 3$`, option_a: "$6$", option_b: "$9$", answer: "B", explanation: "Three times three.", source: "Written for the end-to-end tests", licence: "Original work" });
  await file.setInputFiles({ name: "questions.csv", mimeType: "text/csv", buffer: Buffer.from(`${template.trimEnd()}\n${bad}\n${good}\n`) });
  await page.getByRole("button", { name: "Check this file" }).click();
  await expect(page).toHaveURL(/\/admin\/imports\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: "questions.csv" })).toBeVisible();
  await expect(page.getByTestId("batch-status")).toHaveAttribute("data-status", "preview");

  // Six questions: one wrong, and the rest valid or (when an earlier run left the template's
  // questions in the bank) duplicates.
  await expect(page.getByTestId("count-total")).toHaveText("6");
  await expect(page.getByTestId("count-error")).toHaveText("1");
  const valid = Number(await page.getByTestId("count-valid").innerText());
  const duplicate = Number(await page.getByTestId("count-duplicate").innerText());
  expect(valid + duplicate).toBe(5);
  expect(valid).toBeGreaterThanOrEqual(1);
  await expect(page.getByTestId("import-row")).toHaveCount(6);
  await noSidewaysScroll(page);

  await page.getByRole("button", { name: "Errors (1)" }).click();
  const wrong = page.getByTestId("import-row");
  await expect(wrong).toHaveCount(1);
  await expect(wrong).toHaveAttribute("data-status", "error");
  // The spreadsheet's own row number: two of the template's cells span two lines.
  await expect(wrong.getByRole("rowheader")).toHaveText("6");
  await expect(wrong).toContainText("A row with mistakes");
  await expect(wrong.getByTestId("row-errors")).toContainText('topic Mathematics has no topic called "no-such-topic".');
  await expect(wrong.getByTestId("row-errors")).toContainText("answer The answer must be one letter");
  await expect(wrong.getByTestId("row-errors")).toContainText("option_b Option B is required.");

  await page.getByRole("button", { name: `Duplicates (${duplicate})` }).click();
  if (duplicate > 0) {
    await expect(page.getByTestId("import-row")).toHaveCount(duplicate);
    await expect(page.getByTestId("row-duplicate").first()).toContainText(/\d+% similar to|The same text as|The same question as row/);
  } else {
    await expect(page.getByText("No rows here.")).toBeVisible();
  }
  await page.getByRole("button", { name: `Valid (${valid})` }).click();
  await expect(page.getByTestId("import-row")).toHaveCount(valid);
  await expect(page.getByTestId("import-rows")).toContainText(token);

  // Commit asks first, then says what happened.
  await page.getByRole("button", { name: new RegExp(`^Import ${valid} questions? as drafts$`) }).click();
  const confirm = page.getByRole("dialog", { name: new RegExp(`^Import ${valid} questions?\\?$`) });
  await expect(confirm).toContainText("1 row with errors is left out.");
  await confirm.getByRole("button", { name: "Import as drafts" }).click();
  await expect(page.getByTestId("import-done")).toHaveText(new RegExp(`^${valid} questions? (was|were) imported as drafts\\.$`));
  await expect(page.getByTestId("batch-status")).toHaveAttribute("data-status", "committed");

  // Once imported there is nothing left to press: no second import, no discard.
  await expect(page.getByTestId("commit")).toHaveCount(0);
  await expect(page.getByRole("button", { name: /^Import \d+ question/ })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Discard" })).toHaveCount(0);
  await page.reload();
  await expect(page.getByTestId("committed")).toContainText(`${valid} row`);
  await expect(page.getByRole("button", { name: /^Import \d+ question/ })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Open the draft" })).toHaveCount(valid);

  // The drafts are the editor's own.
  await page.getByRole("link", { name: "See my drafts" }).click();
  await expect(page).toHaveURL(/\/admin\/questions\?(status=draft&mine=1|mine=1&status=draft)$/);
  const drafts = page.getByTestId("question-row");
  await expect(drafts).toHaveCount(valid);
  await expect(page.getByTestId("questions")).toContainText(token);
  await expect(drafts.first().getByTestId("status")).toHaveAttribute("data-status", "draft");
  await expect(drafts.first()).toContainText("Imade");
});

test("an admin gives another account the editor role by its ID, and that account can then use the admin area", async ({ page }, info) => {
  // The newcomer copies their account ID from their Profile page.
  const newcomerEmail = await signUpStudent(page, `adm-newcomer-${info.project.name}`, "Bola");
  const newcomerId = await accountId(page);
  await page.goto("/admin");
  await expect(page.getByTestId("no-access")).toBeVisible();
  await signOut(page);

  await signUpStudent(page, `adm-granter-${info.project.name}`, "Ada");
  const adminId = await accountId(page);
  test.skip(!giveRoles(adminId, "admin"), NEEDS_DB);
  await page.goto("/admin/staff");
  await expect(page.getByTestId("staff-row").filter({ hasText: adminId })).toContainText("Ada (you)");

  // Something that is not an account ID is caught before it is sent.
  await page.getByLabel("Account ID").fill("bola@example.com");
  await page.getByRole("checkbox", { name: /^Editor/ }).check();
  await page.getByRole("button", { name: "Save roles" }).click();
  await expect(page.getByTestId("field-error")).toContainText("An account ID looks like");
  await expect(page.getByLabel("Account ID")).toBeFocused();

  // An account nobody has: the API says so.
  await page.getByLabel("Account ID").fill("00000000-0000-4000-8000-000000000000");
  await page.getByRole("button", { name: "Save roles" }).click();
  await expect(page.getByTestId("staff-error")).toHaveText("That person was not found.");

  await page.getByLabel("Account ID").fill(newcomerId);
  await page.getByRole("button", { name: "Save roles" }).click();
  await expect(page.getByTestId("staff-done")).toHaveText("Bola is now: Editor.");
  const row = page.getByTestId("staff-row").filter({ hasText: newcomerId });
  await expect(row).toContainText("Bola");
  await expect(row).toContainText("Editor");
  await noSidewaysScroll(page);

  // The API will not let an admin remove their own admin role, and the page says why.
  await page.getByTestId("staff-row").filter({ hasText: adminId }).getByRole("button", { name: /Change/ }).click();
  await expect(page.getByLabel("Account ID")).toHaveValue(adminId);
  await expect(page.getByRole("checkbox", { name: /^Admin/ })).toBeChecked();
  await page.getByRole("checkbox", { name: /^Admin/ }).uncheck();
  await page.getByRole("button", { name: "Save roles" }).click();
  await expect(page.getByTestId("staff-error")).toHaveText("You cannot remove your own admin role. Ask another admin to do it.");

  // The grant is in the audit log.
  await page.goto("/admin/audit");
  await page.getByLabel("Kind of thing").selectOption("profile");
  await page.getByLabel("ID of the thing").fill(newcomerId);
  await page.getByRole("button", { name: "Filter" }).click();
  await expect(page.getByTestId("audit-row")).toHaveCount(1);
  await expect(page.getByTestId("audit-row")).toContainText("role.update");
  await page.getByTestId("audit-row").getByRole("button", { name: "Changes" }).click();
  await expect(page.getByTestId("audit-changes")).toContainText('["editor"]');

  // The newcomer now has the link and an editor's sections.
  await signOut(page);
  await signIn(page, newcomerEmail);
  await page.goto("/profile");
  await page.getByRole("link", { name: "Admin" }).click();
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
  await expect(adminNav(page).getByRole("link")).toHaveText(["Back to the app", "Overview", "Questions", "Imports"]);
  await page.goto("/admin/staff");
  await expect(page.getByRole("heading", { name: "You do not have access to this section" })).toBeVisible();
});
