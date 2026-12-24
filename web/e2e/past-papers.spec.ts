import { expect, test } from "@playwright/test";
import { accountId, giveRoles, signUpStudent } from "./helpers";

const NEEDS_DB = "Needs docker to reach the stack's database to give an account the admin role.";
test.describe.configure({ timeout: 120_000 });

test("a question from a past paper can be practised by its year", async ({ page }, info) => {
  // One year per device size, so the two runs do not count each other's question.
  const year = info.project.name === "pixel" ? "1988" : "1987";
  const word = () => Math.random().toString(36).slice(2, 10);
  const token = Array.from({ length: 6 }, word).join(" ");

  await signUpStudent(page, `years-${info.project.name}`, "Ada");
  test.skip(!giveRoles(await accountId(page), "admin"), NEEDS_DB);

  // An admin writes the question with its exam and year, and publishes it.
  await page.goto("/admin/questions/new");
  await page.getByLabel("Subject").selectOption("geography");
  await expect(page.getByLabel("Topic").locator("option", { hasText: "Map Reading and Interpretation" })).toBeAttached();
  await page.getByLabel("Topic").selectOption({ label: "Map Reading and Interpretation" });
  await page.getByLabel("Exam", { exact: true }).selectOption("utme");
  await page.getByLabel("Year").fill(year);
  await page.getByLabel("Question", { exact: true }).fill(`${token} Which line joins places of equal height?`);
  await page.getByLabel("Option A").fill("An isobar");
  await page.getByLabel("Option B").fill("A contour");
  await page.getByLabel("Option C").fill("An isohyet");
  await page.getByLabel("Option D").fill("A meridian");
  await page.getByRole("radio", { name: "Correct answer is B" }).check();
  await page.getByLabel("Explanation").fill("Contours join places of equal height above sea level.");
  await page.getByLabel("Source").fill("Written for the end-to-end tests");
  await page.getByLabel("Licence").fill("Original work");
  await page.getByRole("button", { name: "Save draft" }).click();
  await expect(page).toHaveURL(/\/admin\/questions\/[0-9a-f-]{36}$/);
  const questionUrl = page.url();
  const status = page.getByRole("main").getByTestId("status").first();
  await page.getByRole("button", { name: /submit for review$/i }).click();
  const warning = page.getByRole("dialog", { name: "This may be a duplicate" });
  await expect(status.and(page.locator('[data-status="in_review"]')).or(warning)).toBeVisible();
  if (await warning.isVisible()) await warning.getByRole("button", { name: "Submit anyway" }).click();
  await expect(status).toHaveAttribute("data-status", "in_review");
  await page.getByRole("button", { name: "Publish" }).click();
  await expect(status).toHaveAttribute("data-status", "published");

  // The builder offers it, and the set holds only that year's questions.
  await page.goto("/practice");
  await page.getByLabel("Subject").selectOption("geography");
  const picker = page.getByLabel("Past paper");
  await expect(picker.locator("option", { hasText: new RegExp(`^${year} · \\d+ questions?$`) })).toBeAttached();
  await picker.selectOption(year);
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: /Question 1 of \d+/ })).toBeVisible();
  await expect(page.getByRole("main").getByText(year, { exact: true })).toBeVisible();

  // Retired again, so the bank is left as it was found.
  await page.goto(questionUrl);
  await page.getByRole("button", { name: "Retire" }).click();
  await page.getByRole("dialog", { name: "Retire this question?" }).getByRole("button", { name: "Retire" }).click();
  await expect(status).toHaveAttribute("data-status", "retired");
});
