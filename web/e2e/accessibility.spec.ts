import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { accountId, answer, giveRoles, signUpStudent } from "./helpers";

// Every screen is checked against WCAG 2.2 A and AA with axe, on the smallest phone. axe finds
// what a machine can: names, roles, contrast, tap target sizes, structure.
test.skip(({ viewport }) => viewport?.width !== 360, "One screen size is enough");

const found: string[] = [];
async function check(page: Page, where: string) {
  // The page has to have finished drawing: a heading and a title are the last things to arrive.
  await expect(page.locator("h1").first()).toBeAttached();
  await expect(page).toHaveTitle(/\S/);
  await expect(page.locator(".spinner")).toHaveCount(0);
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"]).analyze();
  for (const v of violations) for (const n of v.nodes) found.push(`${where}: ${v.id} at ${n.target.join(" ")} (${n.failureSummary?.split("\n")[1]?.trim()})`);
}
test.beforeEach(() => void (found.length = 0));
test.afterEach(() => expect(found).toEqual([]));

test("public pages", async ({ page }) => {
  for (const path of ["/", "/exams/utme", "/exams/utme/mathematics", "/privacy", "/terms", "/sign-in", "/sign-up", "/forgot-password", "/offline", "/no-such-page"]) {
    await page.goto(path);
    await check(page, path);
  }
  await page.goto("/try/utme/biology");
  await answer(page, "A");
  await check(page, "trial set, answered");
});

test("student pages", async ({ page }) => {
  test.slow();
  await signUpStudent(page, "axe");
  for (const path of ["/home", "/practice", "/mocks", "/progress", "/wallet", "/profile", "/profile/reports", "/account/delete"]) {
    await page.goto(path);
    await check(page, path);
  }
  await page.goto("/practice?subject=mathematics");
  await expect(page.getByText("Loading topics…")).toHaveCount(0);
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page.getByText("Option A:")).toBeVisible();
  await check(page, "practice question");
  await answer(page, "A");
  await check(page, "practice question, answered");
  await page.getByRole("button", { name: "Report", exact: false }).first().click();
  await check(page, "report a question");

  await page.keyboard.press("Escape");

  await page.goto("/mocks");
  await page.getByLabel("One subject").check();
  await page.getByLabel("Subject", { exact: true }).selectOption("physics");
  await page.getByRole("button", { name: "Review" }).click();
  await expect(page.getByTestId("plan")).toBeVisible();
  await check(page, "mock review");
  await page.getByRole("button", { name: "Start mock exam" }).click();
  await expect(page.getByRole("heading", { name: /Question 1 of \d+/ })).toBeVisible();
  await check(page, "mock question");
  await page.getByRole("button", { name: "All questions" }).click();
  await check(page, "mock question list");
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "Submit", exact: true }).first().click();
  await check(page, "mock submit question");
  await page.getByRole("dialog").getByRole("button", { name: "Submit exam" }).click();
  await expect(page.getByRole("heading", { name: "Mock exam result" })).toBeVisible();
  await check(page, "mock result");
});

test("staff pages", async ({ page }) => {
  await signUpStudent(page, "axe-staff");
  const id = await accountId(page);
  test.skip(!giveRoles(id, "admin"), "Needs docker to reach the stack's database");
  for (const path of ["", "/questions", "/questions/new", "/review", "/imports", "/reports", "/payments", "/wallets", "/staff", "/audit"]) {
    await page.goto(`/admin${path}`);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await check(page, `/admin${path}`);
  }
});
