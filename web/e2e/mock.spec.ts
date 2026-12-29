import { expect, test, type Page, type Response } from "@playwright/test";
import { noSidewaysScroll, signUpStudent, sql } from "./helpers";

/** The option row with this letter. Choosing it saves it: there is no "check answer" in a mock. */
const option = (page: Page, letter: string) => page.getByText(`Option ${letter}:`, { exact: true }).locator("xpath=ancestor::label");
const saved = (page: Page) => page.locator('[data-testid="save-status"][data-status="saved"]');

async function choose(page: Page, letter: string) {
  await option(page, letter).click();
  await expect(option(page, letter).getByRole("radio")).toBeChecked();
}

/** Starts a mock of one subject from the review step and returns its id. */
async function startOneSubject(page: Page, subject: string): Promise<string> {
  await page.goto("/mocks");
  await page.getByLabel("One subject").check();
  await page.getByLabel("Subject", { exact: true }).selectOption(subject);
  await page.getByRole("button", { name: "Review" }).click();
  await expect(page.getByTestId("plan")).toBeVisible();
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await expect(page).toHaveURL(/\/mock\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: /Question 1 of \d+/ })).toBeVisible();
  return page.url().split("/").pop()!;
}

test("a student sits a one-subject mock: answers are kept, nothing is given away, and the result explains every question", async ({ page }, info) => {
  await signUpStudent(page, `mock-${info.project.name}`);

  // Everything the API says about the exam while it is running is kept for inspection.
  let running = true;
  const bodies: Promise<{ url: string; body: string }>[] = [];
  page.on("response", (response: Response) => {
    if (!running || !response.url().includes("/v1/mock-exams") || response.request().method() === "OPTIONS") return;
    bodies.push(response.text().then((body) => ({ url: `${response.request().method()} ${response.url()}`, body }), () => ({ url: response.url(), body: "" })));
  });

  // The Mocks tab offers a new exam; nothing has been sat yet.
  await page.getByRole("link", { name: "Mocks" }).click();
  await expect(page).toHaveURL(/\/mocks$/);
  await expect(page.getByTestId("history-empty")).toBeVisible();
  await noSidewaysScroll(page);

  // Review says what the paper holds, and that it is shortened, before anything starts.
  await page.getByLabel("One subject").check();
  await page.getByLabel("Subject", { exact: true }).selectOption("mathematics");
  await page.getByRole("button", { name: "Review" }).click();
  const plan = page.getByTestId("plan");
  await expect(plan.getByText("Mathematics")).toBeVisible();
  await expect(plan.getByTestId("shortened")).toHaveText(/^Shortened mock: the question bank is still small, so this has \d+ questions instead of \d+ and the time is scaled to match\.$/);
  await expect(plan.getByText("The timer cannot be paused.", { exact: false })).toBeVisible();
  await expect(plan.getByText("Your answers save as you go.")).toBeVisible();
  await noSidewaysScroll(page);
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await expect(page).toHaveURL(/\/mock\/[0-9a-f-]{36}$/);

  // The exam fills the screen: a clock, no tab bar, one subject so no subject tabs.
  const heading = page.getByRole("heading", { name: /Question 1 of \d+/ });
  await expect(heading).toBeVisible();
  const total = Number((await heading.innerText()).split(" of ")[1]);
  expect(total).toBeGreaterThanOrEqual(4);
  await expect(page.getByRole("navigation", { name: "Main" })).toHaveCount(0);
  await expect(page.getByRole("timer")).toHaveText(/^\d{2}:\d{2}$/);
  await expect(page.getByRole("group", { name: "Subjects" })).toHaveCount(0);
  await noSidewaysScroll(page);

  // Answer three questions, then go back and change the second.
  await choose(page, "A");
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await expect(page.getByRole("heading", { name: `Question 2 of ${total}` })).toBeVisible();
  await choose(page, "B");
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await choose(page, "C");
  await page.getByRole("button", { name: "Previous" }).click();
  await expect(page.getByRole("heading", { name: `Question 2 of ${total}` })).toBeVisible();
  await expect(option(page, "B").getByRole("radio")).toBeChecked();
  await choose(page, "D");
  await expect(saved(page)).toBeVisible();

  // Choosing shows nothing about right or wrong.
  await expect(page.getByTestId("feedback")).toHaveCount(0);
  await expect(page.getByText(/Correct answer|Your answer|Not quite/)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Check answer" })).toHaveCount(0);

  // A reload brings every answer back, including the changed one.
  await page.reload();
  await expect(page.getByRole("heading", { name: /Question \d+ of/ })).toBeVisible();
  await page.getByRole("button", { name: "All questions" }).click();
  const grid = page.getByRole("dialog").getByTestId("question-grid");
  await expect(grid.locator('[data-state="answered"]')).toHaveCount(3);
  await grid.getByRole("button", { name: /^Question 2,/ }).click();
  await expect(page.getByRole("heading", { name: `Question 2 of ${total}` })).toBeVisible();
  await expect(option(page, "D").getByRole("radio")).toBeChecked();
  await expect(option(page, "B").getByRole("radio")).not.toBeChecked();
  await page.getByRole("button", { name: "Previous" }).click();
  await expect(option(page, "A").getByRole("radio")).toBeChecked();

  // A flag is a note to self: it marks the grid and survives a reload, and is never sent.
  await page.getByRole("button", { name: "Flag for review" }).click();
  await expect(page.getByRole("button", { name: "Flagged" })).toHaveAttribute("aria-pressed", "true");
  await page.reload();
  await page.getByRole("button", { name: "All questions" }).click();
  await expect(page.getByRole("dialog").getByRole("button", { name: /^Question 1, answered, flagged for review/ })).toBeVisible();
  await page.getByRole("dialog").getByRole("button", { name: "Close" }).click();

  // While the exam runs, the page and every reply from the API are free of answers.
  await expect(page.locator("body")).not.toContainText(/explanation|correct answer/i);
  const seen = await Promise.all(bodies);
  running = false;
  expect(seen.some((r) => r.url.startsWith("POST") && r.url.endsWith("/v1/mock-exams"))).toBe(true);
  expect(seen.some((r) => r.url.startsWith("PUT") && r.url.endsWith("/answers"))).toBe(true);
  expect(seen.filter((r) => r.url.startsWith("GET") && /\/v1\/mock-exams\/[0-9a-f-]{36}$/.test(r.url)).length).toBeGreaterThanOrEqual(2);
  for (const reply of seen) {
    for (const marker of ['"key"', '"explanation"', '"isCorrect"', '"correctOptionId"']) {
      expect(reply.body, `${reply.url} must not contain ${marker}`).not.toContain(marker);
    }
  }

  // Submitting asks first, and says how much is unanswered.
  await page.getByRole("button", { name: "Submit", exact: true }).first().click();
  const dialog = page.getByRole("dialog", { name: "Submit your exam?" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByTestId("submit-counts")).toContainText(`You have ${total - 3} unanswered questions.`);
  await dialog.getByRole("button", { name: "Keep working" }).click();
  await expect(dialog).toBeHidden();
  await page.getByRole("button", { name: "Submit", exact: true }).first().click();
  await dialog.getByRole("button", { name: "Submit exam" }).click();

  // The result: a score, the shortened note, topics, and every question explained.
  await expect(page.getByRole("heading", { name: "Mock exam result" })).toBeVisible();
  await expect(page.getByTestId("score")).toHaveText(/^\d+(\.\d+)? \/ \d+$/);
  await expect(page.getByTestId("shortened")).toBeVisible();
  await expect(page.getByTestId("auto-submitted")).toHaveCount(0);
  await expect(page.getByTestId("topics").getByRole("listitem").first()).toContainText(/\d+ of \d+/);
  await expect(page.getByText(/^Time used: /)).toBeVisible();
  const review = page.getByTestId("review");
  await expect(review.locator("> li")).toHaveCount(total);
  await expect(review.getByTestId("feedback")).toHaveCount(total);
  await expect(review.getByTestId("feedback").first()).not.toBeEmpty();
  await expect(review.getByText(/✓ Correct answer/)).toHaveCount(total);
  await noSidewaysScroll(page);

  // The filters narrow the review.
  await page.getByRole("button", { name: /^Unanswered \(\d+\)$/ }).click();
  await expect(review.locator("> li")).toHaveCount(total - 3);
  await expect(review.locator('> li[data-outcome="unanswered"]')).toHaveCount(total - 3);
  const wrong = Number((await page.getByRole("button", { name: /^Wrong \(\d+\)$/ }).innerText()).match(/\((\d+)\)/)![1]);
  await page.getByRole("button", { name: /^Wrong \(\d+\)$/ }).click();
  await expect(review.locator("> li")).toHaveCount(wrong);
  await expect(page.getByRole("link", { name: "Practise your missed questions" })).toHaveAttribute("href", "/practice");

  // Back on the Mocks tab the exam is in the history, and a new one can be started.
  await page.getByRole("link", { name: "Back to mock exams" }).click();
  await expect(page).toHaveURL(/\/mocks$/);
  await expect(page.getByTestId("history").getByRole("link")).toHaveCount(1);
  await expect(page.getByTestId("history").getByRole("link")).toContainText("Mathematics");
  await expect(page.getByRole("button", { name: "Review" })).toBeVisible();
});

test("a full sitting is reviewed, started and shows a tab for each of its four subjects", async ({ page }, info) => {
  await signUpStudent(page, `sitting-${info.project.name}`);
  await page.goto("/mocks");

  // The compulsory subject is ticked and cannot be unticked; exactly three more are needed.
  await expect(page.getByLabel("Full sitting")).toBeChecked();
  const english = page.getByRole("checkbox", { name: /Use of English/ });
  await expect(english).toBeChecked();
  await expect(english).toBeDisabled();
  await expect(page.getByRole("button", { name: "Review" })).toBeDisabled();
  for (const name of ["Mathematics", "Physics", "Chemistry"]) await page.getByRole("checkbox", { name, exact: true }).check();
  await expect(page.getByTestId("sitting-count")).toHaveText("4 of 4 chosen.");
  await expect(page.getByRole("checkbox", { name: "Biology", exact: true })).toBeDisabled();

  await page.getByRole("button", { name: "Review" }).click();
  const plan = page.getByTestId("plan");
  await expect(plan.getByRole("heading", { name: /Full sitting/ })).toBeVisible();
  for (const name of ["Use of English", "Mathematics", "Physics", "Chemistry"]) await expect(plan.getByText(name, { exact: true })).toBeVisible();
  await expect(plan.getByText("400", { exact: true })).toBeVisible();
  await noSidewaysScroll(page);

  await page.getByRole("button", { name: "Start mock exam" }).click();
  await expect(page).toHaveURL(/\/mock\/[0-9a-f-]{36}$/);
  const examUrl = page.url();
  const tabs = page.getByRole("group", { name: "Subjects" }).getByRole("button");
  await expect(tabs).toHaveCount(4);
  await expect(tabs.first()).toHaveAttribute("aria-pressed", "true");
  await noSidewaysScroll(page);

  // Each tab opens its own subject and counts its own answers.
  await page.getByRole("button", { name: /^Physics:/ }).click();
  await expect(page.getByRole("button", { name: /^Physics:/ })).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("heading", { name: /Question 1 of \d+/ })).toBeVisible();
  await choose(page, "A");
  await expect(page.getByRole("button", { name: /^Physics: 1 of \d+ answered$/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Use of English: 0 of \d+ answered$/ })).toBeVisible();
  await expect(saved(page)).toBeVisible();

  // One exam at a time: the Mocks tab offers to continue this one instead of a new start.
  await page.goto("/mocks");
  const card = page.getByTestId("continue");
  await expect(card.getByRole("heading", { name: "Continue your mock exam" })).toBeVisible();
  await expect(card).toContainText(/About \d+ minutes left/);
  await expect(page.getByRole("button", { name: "Review" })).toHaveCount(0);
  await card.getByRole("link", { name: "Continue" }).click();
  await expect(page).toHaveURL(examUrl);
  await expect(page.getByRole("button", { name: /^Physics: 1 of \d+ answered$/ })).toBeVisible();
});

test("when time runs out the next answer is refused and the exam is submitted automatically", async ({ page }, info) => {
  await signUpStudent(page, `timeout-${info.project.name}`);
  const id = await startOneSubject(page, "biology");
  await choose(page, "A");
  await expect(saved(page)).toBeVisible();

  // The deadline belongs to the server, so the test moves it there.
  const moved = sql(`UPDATE attempts SET deadline_at = now() - interval '1 minute' WHERE id = '${id}'`);
  test.skip(!moved, "Needs docker to reach the stack's database (docker compose service `db`, or container edumart-db-1) to move the deadline.");

  await page.getByRole("button", { name: "Next", exact: true }).click();
  await option(page, "B").click();

  await expect(page.getByRole("heading", { name: "Mock exam result" })).toBeVisible();
  await expect(page.getByTestId("auto-submitted")).toHaveText("Time ran out — your exam was submitted automatically.");
  // Only the answer saved in time counts.
  await expect(page.getByRole("button", { name: /^Unanswered \(\d+\)$/ })).toHaveText(/\((\d+)\)/);
  const review = page.getByTestId("review");
  await expect(review.locator('> li:not([data-outcome="unanswered"])')).toHaveCount(1);
  await expect(page.getByTestId("score")).toBeVisible();

  await page.goto("/mocks");
  await expect(page.getByTestId("history").getByRole("link")).toContainText("Time ran out");
});

test("when the countdown reaches zero on the device, the exam locks and the server's result is shown", async ({ page }, info) => {
  await signUpStudent(page, `zero-${info.project.name}`);
  const id = await startOneSubject(page, "chemistry");
  await choose(page, "C");
  await expect(saved(page)).toBeVisible();

  const moved = sql(`UPDATE attempts SET deadline_at = now() + interval '6 seconds' WHERE id = '${id}'`);
  test.skip(!moved, "Needs docker to reach the stack's database (docker compose service `db`, or container edumart-db-1) to move the deadline.");

  // The new deadline arrives with the reload; the last minutes are drawn as a warning.
  await page.reload();
  await expect(page.getByRole("timer")).toHaveText(/^00:0\d$/);
  await expect(page.getByTestId("timer")).toHaveAttribute("data-warning", "true");

  await expect(page.getByText("Time is up. Submitting your exam…")).toBeVisible({ timeout: 15_000 });
  await expect(page.getByRole("radio").first()).toBeDisabled();
  await expect(page.getByRole("heading", { name: "Mock exam result" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("auto-submitted")).toBeVisible();
  await expect(page.getByTestId("review").locator('> li:not([data-outcome="unanswered"])')).toHaveCount(1);
});

test("answers given while the connection is down are kept on the device and sent when it returns", async ({ page }, info) => {
  await signUpStudent(page, `offline-${info.project.name}`);
  await startOneSubject(page, "physics");
  await choose(page, "A");
  await expect(saved(page)).toBeVisible();

  // Saves stop getting through.
  let down = true;
  await page.route("**/v1/mock-exams/*/answers", (route) => (down ? route.abort() : route.continue()));
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await choose(page, "B");
  await expect(page.getByTestId("save-status")).toHaveText("Offline — answers will be sent when you are back online");

  // Submitting is refused rather than losing the unsent answer.
  await page.getByRole("button", { name: "Submit", exact: true }).first().click();
  const dialog = page.getByRole("dialog", { name: "Submit your exam?" });
  await dialog.getByRole("button", { name: "Submit exam" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Your answers could not be sent");
  await dialog.getByRole("button", { name: "Keep working" }).click();

  // Leaving with an unsent answer warns; after the reload the answer is still there and goes out.
  let warned = false;
  // The connection returns while the page is held by the warning. Any sooner, and the page's own
  // retry could send the answer before the reload.
  page.once("dialog", (d) => {
    warned = d.type() === "beforeunload";
    down = false;
    void d.accept();
  });
  // The answer goes out either as the page is left or right after it loads again.
  await page.reload();
  expect(warned).toBe(true);
  await expect(saved(page)).toBeVisible();
  await page.getByRole("button", { name: "All questions" }).click();
  await expect(page.getByRole("dialog").getByTestId("question-grid").locator('[data-state="answered"]')).toHaveCount(2);

  // A second reload reads the same two answers back from the server.
  await page.reload();
  await page.getByRole("button", { name: "All questions" }).click();
  await expect(page.getByRole("dialog").getByTestId("question-grid").locator('[data-state="answered"]')).toHaveCount(2);
});

test("someone else's mock exam, or one that does not exist, is not found", async ({ page }, info) => {
  await signUpStudent(page, `missing-${info.project.name}`);
  await page.goto("/mock/00000000-0000-4000-8000-000000000000");
  await expect(page.getByRole("main").getByRole("alert")).toContainText(/mock exam/i);
  await expect(page.getByRole("link", { name: "Back to mock exams" })).toBeVisible();
});

test("practice waits while a mock exam runs, and shows the way back to it", async ({ page }, info) => {
  await signUpStudent(page, `mock-guard-${info.project.name}`);
  await page.goto("/practice?subject=physics");
  await expect(page.getByText("Loading topics…")).toHaveCount(0);
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  const openSet = page.url();

  await startOneSubject(page, "physics");
  await page.goto(openSet);
  await expect(page.getByRole("main")).toContainText("Your mock exam is still running.");
  await noSidewaysScroll(page);
  await page.getByRole("link", { name: "Go to your mock exams" }).click();
  await expect(page).toHaveURL(/\/mocks$/);

  await page.goto("/practice?subject=physics");
  await expect(page.getByText("Loading topics…")).toHaveCount(0);
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Your mock exam is still running." })).toBeVisible();
});
