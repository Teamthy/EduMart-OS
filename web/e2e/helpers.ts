import { expect, type Page } from "@playwright/test";

/** Creates an account and completes setup for UTME, ending on the home screen. */
export async function signUpStudent(page: Page, label: string, firstName = "Ngozi") {
  const email = `e2e-${label}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
  await page.goto("/sign-up");
  await page.getByLabel("First name").fill(firstName);
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill("correct-horse-battery");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/welcome$/);
  await page.getByLabel("UTME").check();
  await page.getByRole("group", { name: "Are you under 18?" }).getByLabel("No").check();
  await page.getByLabel(/accept the/).check();
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page).toHaveURL(/\/home$/);
  return email;
}

/** Picks the option with this letter and checks it. Returns whether it was marked correct. */
export async function answer(page: Page, letter: string): Promise<boolean> {
  await page.getByText(`Option ${letter}:`).locator("xpath=ancestor::label").click();
  await page.getByRole("button", { name: "Check answer" }).click();
  const feedback = page.getByTestId("feedback");
  await expect(feedback).toBeVisible();
  return (await feedback.getByRole("heading").innerText()) === "Correct";
}

export async function noSidewaysScroll(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
}
