import { expect, test, type Page, type Request } from "@playwright/test";
import { accountId, givePoints, giveRoles, noSidewaysScroll, setQuestionsServedToday, signIn, signOut, signUpStudent, sql } from "./helpers";

// Payments go to the stand-in for Paystack (e2e/paystack-stand-in.mjs), which the API must have
// been started with: see docs/v1/PAYMENTS.md.
const NEEDS_DB = "Needs docker to reach the stack's database (docker compose service `db`, or container edumart-db-1).";
const balance = (page: Page) => page.getByTestId("balance");
const dialog = (page: Page) => page.getByTestId("points-dialog");
const result = (page: Page) => page.getByTestId("return");

/** Every request that opens a payment, a practice set or a mock exam, as it was sent. */
function record(page: Page, path: string): { usePoints?: boolean; maxPoints?: number; clientRequestId?: string }[] {
  const bodies: { usePoints?: boolean; maxPoints?: number; clientRequestId?: string }[] = [];
  page.on("request", (r: Request) => {
    if (r.method() === "POST" && r.url().endsWith(path)) bodies.push(r.postDataJSON());
  });
  return bodies;
}

async function expectBalance(page: Page, points: string) {
  await page.goto("/wallet");
  await expect(balance(page)).toHaveText(points);
}

/** Chooses ₦200 and goes to the checkout page. */
async function openCheckout(page: Page) {
  await page.goto("/wallet");
  await page.getByRole("button", { name: "₦200", exact: true }).click();
  await expect(page.getByTestId("top-up-gives")).toHaveText("₦200 gives 200 points.");
  await page.getByRole("button", { name: "Pay with Paystack" }).click();
  await expect(page.getByRole("heading", { name: "Test checkout" })).toBeVisible();
}

/** Asks the builder for ten Biology questions. */
async function askForTen(page: Page) {
  await page.goto("/practice?subject=biology");
  await expect(page.getByTestId("free-left")).toBeVisible();
  await expect(page.getByText("Loading topics…")).toHaveCount(0);
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
}

async function reviewSubjectMock(page: Page, subject: string) {
  await page.goto("/mocks");
  await page.getByLabel("One subject").check();
  await page.getByLabel("Subject", { exact: true }).selectOption(subject);
  await page.getByRole("button", { name: "Review" }).click();
  await expect(page.getByTestId("plan")).toBeVisible();
}

test("a student tops up ₦200, pays, and has 200 points", async ({ page }, info) => {
  await signUpStudent(page, `topup-${info.project.name}`);
  await page.goto("/profile");
  await expect(page.getByTestId("points-link")).toContainText("0 points");
  await page.getByTestId("points-link").click();
  await expect(page).toHaveURL(/\/wallet$/);
  await expect(balance(page)).toHaveText("0 points");
  await expect(page.getByTestId("free")).toContainText("20 of 20");
  await expect(page.getByTestId("free")).toContainText("1 free mock exam left");
  await expect(page.getByTestId("prices")).toContainText("50 points");
  await noSidewaysScroll(page);

  // An amount outside the limits is refused beside the field, and nothing is opened.
  await page.getByLabel("Or type an amount in naira").fill("199");
  await page.getByRole("button", { name: "Pay with Paystack" }).click();
  await expect(page.getByText("The smallest top-up is ₦200.")).toBeVisible();
  await expect(page.getByLabel("Or type an amount in naira")).toBeFocused();

  await openCheckout(page);
  await page.getByRole("button", { name: "Pay", exact: true }).click();
  await expect(page).toHaveURL(/\/wallet\/return\?.*reference=/);
  await expect(page.getByRole("heading", { name: "200 points added" })).toBeVisible();
  await expect(result(page)).toContainText("You now have 200 points.");
  await noSidewaysScroll(page);

  // Loading the page again says the same and adds nothing.
  await page.reload();
  await expect(page.getByRole("heading", { name: "200 points added" })).toBeVisible();
  await page.getByRole("link", { name: "Go to your points" }).click();
  await expect(balance(page)).toHaveText("200 points");
  const history = page.getByTestId("history").getByRole("listitem");
  await expect(history).toHaveCount(1);
  await expect(history).toContainText("Top-up");
  await expect(history).toContainText("+200");
  await expect(page.getByTestId("unfinished")).toHaveCount(0);
});

test("a declined payment and a made-up reference add nothing", async ({ page }, info) => {
  const email = await signUpStudent(page, `declined-${info.project.name}`);
  await openCheckout(page);
  await page.getByRole("button", { name: "Decline" }).click();
  await expect(page.getByRole("heading", { name: "The payment did not go through" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Try again" })).toHaveAttribute("href", "/wallet");
  await expectBalance(page, "0 points");
  await expect(page.getByTestId("history-empty")).toBeVisible();

  await page.goto("/wallet/return?reference=edm_made_up&trxref=edm_made_up");
  await expect(page.getByRole("heading", { name: "We cannot find this payment" })).toBeVisible();
  await page.goto("/wallet/return");
  await expect(page.getByRole("heading", { name: "We cannot find this payment" })).toBeVisible();
  await expectBalance(page, "0 points");

  // Signed out, the page keeps its address through signing in.
  await signOut(page);
  await page.goto("/wallet/return?reference=edm_made_up");
  await page.getByRole("link", { name: "Sign in" }).click();
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill("correct-horse-battery");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/wallet\/return\?reference=edm_made_up$/);
  await expect(page.getByRole("heading", { name: "We cannot find this payment" })).toBeVisible();
});

test("a payment left on the checkout page is not counted, and can be continued", async ({ page }, info) => {
  await signUpStudent(page, `unfinished-${info.project.name}`);
  await openCheckout(page);
  const checkout = page.url();
  await page.goto("/wallet");
  await expect(balance(page)).toHaveText("0 points");
  await page.getByTestId("unfinished").getByRole("link", { name: "I have paid" }).click();
  await expect(result(page)).toHaveAttribute("data-state", "checking");
  await expect(page.getByRole("heading", { name: "Checking your payment…" })).toBeVisible();
  await page.goto("/wallet");
  await expect(page.getByRole("link", { name: "Continue payment" })).toHaveAttribute("href", checkout);
  await page.getByRole("link", { name: "Continue payment" }).click();
  await page.getByRole("button", { name: "Pay", exact: true }).click();
  // Paystack was asked a moment ago, so this may take one more look.
  await expect(page.getByRole("heading", { name: "200 points added" })).toBeVisible({ timeout: 40_000 });
});

test("a student out of free questions is asked before any point is spent", async ({ page }, info) => {
  await signUpStudent(page, `spend-${info.project.name}`);
  const id = await accountId(page);
  test.skip(!setQuestionsServedToday(id, 20), NEEDS_DB);
  const sent = record(page, "/v1/practice-sets");

  // No points: the cost is stated, there is a way to top up and no way to go on.
  await askForTen(page);
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page)).toContainText("10 points more");
  await expect(dialog(page)).toContainText(/at midnight, in /);
  await expect(dialog(page).getByRole("link", { name: "Top up" })).toHaveAttribute("href", "/wallet");
  await expect(dialog(page).getByRole("button", { name: /^Use / })).toHaveCount(0);
  await noSidewaysScroll(page);

  // With points: cancelling charges nothing, by the button or by Escape.
  expect(givePoints(id, 25)).toBe(true);
  await askForTen(page);
  await expect(dialog(page)).toContainText("Left after");
  await expect(dialog(page)).toContainText("15 points");
  await dialog(page).getByRole("button", { name: "Not now" }).click();
  await expect(dialog(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Start practice" })).toBeFocused();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(dialog(page)).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog(page)).toHaveCount(0);
  expect(sent.every((b) => b.usePoints === undefined)).toBe(true);
  await expectBalance(page, "25 points");

  // Confirming charges what the button said, once, for the same request.
  await askForTen(page);
  await dialog(page).getByRole("button", { name: "Use 10 points" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: "Question 1 of 10" })).toBeVisible();
  await expect(page.getByTestId("set-charged")).toHaveText("This set cost 10 points.");
  const [asked, confirmed] = sent.slice(-2);
  expect(asked?.usePoints).toBeUndefined();
  expect(confirmed?.usePoints).toBe(true);
  expect(confirmed?.maxPoints).toBe(10);
  expect(confirmed?.clientRequestId).toBe(asked?.clientRequestId);
  await expectBalance(page, "15 points");
  const latest = page.getByTestId("history").getByRole("listitem").first();
  await expect(latest).toContainText("Practice set");
  await expect(latest).toContainText("−10");
});

test("with some free questions left the student chooses the free ones or all of them", async ({ page }, info) => {
  await signUpStudent(page, `choice-${info.project.name}`);
  const id = await accountId(page);
  test.skip(!setQuestionsServedToday(id, 16) || !givePoints(id, 20), NEEDS_DB);

  await askForTen(page);
  await expect(dialog(page).getByRole("heading", { name: "Only 4 free questions left today" })).toBeVisible();
  await expect(dialog(page).getByRole("button", { name: "All 10 for 6 points" })).toBeVisible();
  await noSidewaysScroll(page);
  await dialog(page).getByRole("button", { name: "Use the 4 free ones" }).click();
  await expect(page.getByRole("heading", { name: "Question 1 of 4" })).toBeVisible();
  await expect(page.getByTestId("set-shortened")).toContainText("4 free questions were left");
  await expectBalance(page, "20 points");

  // The price is looked up again before paying: if it moved, the student is asked again.
  expect(setQuestionsServedToday(id, 16)).toBe(true);
  await askForTen(page);
  await expect(dialog(page).getByRole("button", { name: "All 10 for 6 points" })).toBeVisible();
  expect(setQuestionsServedToday(id, 17)).toBe(true);
  await dialog(page).getByRole("button", { name: "All 10 for 6 points" }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("The price changed");
  await dialog(page).getByRole("button", { name: "All 10 for 7 points" }).click();
  await expect(page.getByRole("heading", { name: "Question 1 of 10" })).toBeVisible();
  await expectBalance(page, "13 points");
});

test("a price that goes up after the last look is refused by the API and asked about again", async ({ page }, info) => {
  await signUpStudent(page, `ceiling-${info.project.name}`);
  const id = await accountId(page);
  test.skip(!setQuestionsServedToday(id, 16) || !givePoints(id, 20), NEEDS_DB);

  // Another device takes a free question while the paid request is on its way.
  let moved = false;
  await page.route("**/v1/practice-sets", async (route) => {
    if (!moved && route.request().method() === "POST" && route.request().postDataJSON().usePoints) {
      moved = true;
      expect(setQuestionsServedToday(id, 17)).toBe(true);
    }
    await route.continue();
  });
  await askForTen(page);
  await dialog(page).getByRole("button", { name: "All 10 for 6 points" }).click();
  await expect(dialog(page).getByRole("alert")).toContainText("The price changed");
  await dialog(page).getByRole("button", { name: "All 10 for 7 points" }).click();
  await expect(page.getByTestId("set-charged")).toHaveText("This set cost 7 points.");
  await expectBalance(page, "13 points");
});

test("practice still starts, and still asks, when the wallet cannot be loaded", async ({ page }, info) => {
  await signUpStudent(page, `nowallet-${info.project.name}`);
  const id = await accountId(page);
  await page.route("**/v1/me/wallet", (route) => route.abort());
  const begin = async () => {
    await page.goto("/practice?subject=biology");
    await page.getByRole("button", { name: "10", exact: true }).click();
    await page.getByRole("button", { name: "Start practice" }).click();
  };
  await begin();
  await expect(page.getByRole("heading", { name: "Question 1 of 10" })).toBeVisible();
  test.skip(!setQuestionsServedToday(id, 20) || !givePoints(id, 10), NEEDS_DB);
  await begin();
  await dialog(page).getByRole("button", { name: "Use 10 points" }).click();
  await expect(page.getByRole("heading", { name: "Question 1 of 10" })).toBeVisible();
});

test("the suggestion on the home screen asks before spending too", async ({ page }, info) => {
  await signUpStudent(page, `suggest-${info.project.name}`);
  const id = await accountId(page);
  // With a subject chosen the suggestion builds a set at once; without one it opens the builder.
  const chose = sql(`INSERT INTO profile_subjects (profile_id, exam_subject_id)
    SELECT '${id}', es.id FROM exam_subjects es JOIN exams e ON e.id = es.exam_id JOIN subjects s ON s.id = es.subject_id WHERE e.code = 'utme' AND s.slug = 'biology'`);
  test.skip(!chose, NEEDS_DB);
  test.skip(!setQuestionsServedToday(id, 20) || !givePoints(id, 50), NEEDS_DB);

  await page.goto("/home");
  const start = page.getByTestId("next-step").getByRole("button", { name: "Start practice" });
  await start.click();
  const spend = dialog(page).getByRole("button", { name: /^Use \d+ points?$/ });
  const cost = Number((await spend.innerText()).match(/\d+/)![0]);
  await dialog(page).getByRole("button", { name: "Not now" }).click();
  await expect(start).toBeEnabled();
  await start.click();
  await spend.click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  await expectBalance(page, `${50 - cost} points`);
});

test("the second mock exam shows its cost and needs a yes", async ({ page }, info) => {
  await signUpStudent(page, `mockcost-${info.project.name}`);
  const id = await accountId(page);
  await reviewSubjectMock(page, "biology");
  await expect(page.getByTestId("plan-cost")).toContainText("This is your free mock exam.");
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await expect(page).toHaveURL(/\/mock\/[0-9a-f-]{36}$/);
  await page.getByRole("button", { name: "Submit", exact: true }).first().click();
  await page.getByRole("dialog", { name: "Submit your exam?" }).getByRole("button", { name: "Submit exam" }).click();
  await expect(page.getByRole("heading", { name: "Mock exam result" })).toBeVisible();

  // Nothing in the wallet: the shortfall is stated on the review and there is no way to go on.
  await reviewSubjectMock(page, "physics");
  await expect(page.getByTestId("plan-cost")).toContainText("You need 20 points more.");
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await expect(dialog(page).getByRole("link", { name: "Top up" })).toBeVisible();
  await expect(dialog(page).getByRole("button", { name: /^Use / })).toHaveCount(0);

  test.skip(!givePoints(id, 30), NEEDS_DB);
  await reviewSubjectMock(page, "physics");
  await expect(page.getByTestId("plan-cost")).toContainText("20 points");
  await expect(page.getByTestId("plan-cost")).toContainText("30 points");
  await noSidewaysScroll(page);
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await dialog(page).getByRole("button", { name: "Not now" }).click();
  await expect(page).toHaveURL(/\/mocks$/);
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await dialog(page).getByRole("button", { name: "Use 20 points" }).click();
  await expect(page).toHaveURL(/\/mock\/[0-9a-f-]{36}$/);
  await expectBalance(page, "10 points");
  await expect(page.getByTestId("history").getByRole("listitem").first()).toContainText("Mock exam");
});

test("tapping pay twice opens one payment", async ({ page }, info) => {
  await signUpStudent(page, `double-${info.project.name}`);
  const sent = record(page, "/v1/payments");
  await page.goto("/wallet");
  await page.getByRole("button", { name: "₦500", exact: true }).click();
  await page.getByRole("button", { name: "Pay with Paystack" }).dblclick();
  await expect(page.getByRole("heading", { name: "Test checkout" })).toBeVisible();
  expect(sent).toHaveLength(1);
  await page.goto("/wallet");
  await expect(page.getByTestId("unfinished").getByRole("listitem")).toHaveCount(1);
});

test("a reply lost on the way is retried as the same payment", async ({ page }, info) => {
  await signUpStudent(page, `lost-${info.project.name}`);
  const sent = record(page, "/v1/payments");
  await page.goto("/wallet");
  // The API opens the payment, but its first answer never reaches the phone.
  await page.route("**/v1/payments", async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    await route.fetch();
    await route.abort();
  });
  await page.getByRole("button", { name: "₦500", exact: true }).click();
  await page.getByRole("button", { name: "Pay with Paystack" }).click();
  await expect(page.locator("form").getByRole("alert")).toBeVisible();
  await page.unroute("**/v1/payments");
  await page.getByRole("button", { name: "Pay with Paystack" }).click();
  await expect(page.getByRole("heading", { name: "Test checkout" })).toBeVisible();
  expect(sent).toHaveLength(2);
  expect(sent[1]?.clientRequestId).toBe(sent[0]?.clientRequestId);
  await page.goto("/wallet");
  await expect(page.getByTestId("unfinished").getByRole("listitem")).toHaveCount(1);
});

test("an admin finds a payment, adjusts the wallet, and the student sees it; other staff do not see payments", async ({ page }, info) => {
  test.setTimeout(120_000);
  const student = await signUpStudent(page, `adjusted-${info.project.name}`, "Amaka");
  const id = await accountId(page);
  await openCheckout(page);
  await page.getByRole("button", { name: "Pay", exact: true }).click();
  await expect(page.getByRole("heading", { name: "200 points added" })).toBeVisible();
  await signOut(page);

  await signUpStudent(page, `payadmin-${info.project.name}`, "Bola");
  const adminId = await accountId(page);
  test.skip(!giveRoles(adminId, "admin"), NEEDS_DB);
  await page.goto("/admin");
  const nav = page.getByRole("navigation", { name: "Admin" });
  await nav.getByRole("link", { name: "Payments" }).click();
  await expect(page.getByRole("heading", { name: "Payments", exact: true })).toBeVisible();

  // The payment is found by the student's account ID, and checked again without changing it.
  await page.getByLabel("Student’s account ID").fill("not an id");
  await page.getByRole("button", { name: "Filter" }).click();
  await expect(page.getByLabel("Student’s account ID")).toBeFocused();
  await page.getByLabel("Student’s account ID").fill(id);
  await page.getByRole("button", { name: "Filter" }).click();
  await expect(page.getByTestId("payment-row")).toHaveCount(1);
  await expect(page.getByTestId("payment-row")).toContainText("Paid");
  await noSidewaysScroll(page);
  await page.getByTestId("payment-row").getByRole("rowheader").getByRole("link").click();
  await expect(page.getByTestId("credited")).toHaveText("Yes");
  await page.getByRole("button", { name: "Check with Paystack again" }).click();
  await expect(page.getByTestId("checked")).toContainText("The points are in the wallet.");
  await noSidewaysScroll(page);

  // One that needs a look is marked as dealt with, with a note, and leaves the list.
  expect(sql(`UPDATE payments SET needs_review = true, review_reason = 'refund.processed' WHERE profile_id = '${id}'`)).toBe(true);
  await page.reload();
  await expect(page.getByTestId("review-reason")).toContainText("Paystack reported a refund");
  await page.getByRole("button", { name: "Mark as dealt with" }).click();
  const dealt = page.getByRole("dialog", { name: "Mark this payment as dealt with?" });
  await dealt.getByRole("button", { name: "Mark as dealt with" }).click();
  await expect(dealt.getByRole("alert")).toHaveText("Say what was done.");
  await dealt.getByLabel("What was done?").fill("Took the points back");
  await noSidewaysScroll(page);
  await dealt.getByRole("button", { name: "Mark as dealt with" }).click();
  await expect(page.getByTestId("review-reason")).toHaveCount(0);
  await expect(page.getByTestId("checked")).toHaveText("Marked as dealt with.");

  // The wallet opens by account ID. A change needs a reason and a confirmation that names it.
  await nav.getByRole("link", { name: "Payments" }).click();
  await page.getByLabel("Open a student’s wallet by account ID").fill(id);
  await page.getByRole("button", { name: "Open wallet" }).click();
  await expect(page.getByRole("heading", { name: "Amaka’s wallet" })).toBeVisible();
  await expect(page.getByTestId("admin-balance")).toHaveText("200 points");
  await page.getByLabel("Take points away").check();
  await page.getByLabel("Number of points").fill("50");
  await page.getByRole("button", { name: "Review the change" }).click();
  await expect(page.getByText("Say why.")).toBeVisible();
  await page.getByLabel("Why").fill("Refunded in Paystack");
  await page.getByRole("button", { name: "Review the change" }).click();
  const confirm = page.getByRole("dialog", { name: "Take away 50 points?" });
  await expect(confirm).toContainText("will hold 150 points");
  // The first reply is lost on the way back. Pressing again makes the change once.
  await page.route("**/adjust", async (route) => {
    await route.fetch();
    await route.abort();
  }, { times: 1 });
  await confirm.getByRole("button", { name: "Take away 50 points" }).click();
  await expect(confirm.getByRole("alert")).toContainText("only once");
  await confirm.getByRole("button", { name: "Take away 50 points" }).click();
  await expect(page.getByTestId("admin-balance")).toHaveText("150 points");
  await expect(page.getByTestId("ledger-row")).toHaveCount(2);
  await expect(page.getByTestId("ledger-row").first()).toContainText("Refunded in Paystack");
  await expect(page.getByTestId("ledger-row").first()).toContainText(adminId);
  await noSidewaysScroll(page);

  // More than the wallet holds is refused by the API, in its own words.
  await page.getByLabel("Take points away").check();
  await page.getByLabel("Number of points").fill("151");
  await page.getByLabel("Why").fill("Too many");
  await page.getByRole("button", { name: "Review the change" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Take away 151 points" }).click();
  await expect(page.getByRole("dialog").getByRole("alert")).toContainText("cannot go below zero");
  await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByTestId("admin-balance")).toHaveText("150 points");
  await signOut(page);

  await signIn(page, student);
  await expectBalance(page, "150 points");
  const latest = page.getByTestId("history").getByRole("listitem").first();
  await expect(latest).toContainText("Adjustment by Edumart");
  await expect(latest).toContainText("−50");
  await expect(page.getByText("Refunded in Paystack")).toHaveCount(0);

  // An editor is staff, but payments are for admins.
  expect(giveRoles(id, "editor")).toBe(true);
  await page.goto("/admin");
  await expect(nav.getByRole("link", { name: "Questions" })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Payments" })).toHaveCount(0);
  for (const path of ["/admin/payments", `/admin/wallets/${id}`]) {
    await page.goto(path);
    await expect(page.getByTestId("no-access")).toBeVisible();
  }
});

test("while payments are off the prices are shown and nothing can be paid", async ({ page }, info) => {
  await signUpStudent(page, `closed-${info.project.name}`);
  await page.route("**/v1/pricing", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), purchasable: false } });
  });
  await page.goto("/wallet");
  await expect(page.getByRole("heading", { name: "Top-ups are not open yet" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Pay with Paystack" })).toHaveCount(0);
  await expect(page.getByLabel("Or type an amount in naira")).toHaveCount(0);
  await expect(page.getByTestId("prices")).toContainText("Each practice question after the free ones");
  await noSidewaysScroll(page);
});
