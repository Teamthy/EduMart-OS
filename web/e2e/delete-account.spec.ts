import { expect, test } from "@playwright/test";
import { accountId, givePoints, noSidewaysScroll, PASSWORD, signUpStudent } from "./helpers";

test("a student deletes their account, and it is gone", async ({ page }, info) => {
  const email = await signUpStudent(page, `delete-${info.project.name}`);
  const id = await accountId(page);
  const hasPoints = givePoints(id, 250);

  await page.goto("/profile");
  await page.getByRole("link", { name: "Delete your account" }).click();
  await expect(page.getByTestId("points-lost")).toContainText(hasPoints ? "250 points" : "no points");
  await noSidewaysScroll(page);

  // A slip of the finger deletes nothing.
  await page.getByRole("button", { name: "Delete my account" }).click();
  await expect(page.getByText("Type DELETE to confirm.")).toBeVisible();

  await page.getByLabel("Type DELETE to confirm").fill("delete");
  await page.getByRole("button", { name: "Delete my account" }).click();
  await expect(page.getByRole("heading", { name: "Your account has been deleted" })).toBeVisible();
  await expect.poll(() => page.evaluate(() => Object.keys(window.localStorage).filter((k) => k.startsWith("edumart-auth")))).toEqual([]);

  // The sign-in is gone too, and the address is free to be used again.
  await page.goto("/sign-in");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByText("That email or password is not correct.")).toBeVisible();

  await page.goto("/sign-up");
  await page.getByLabel("First name").fill("Ngozi");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/welcome$/);
});

test("the page asks a visitor to sign in", async ({ page }) => {
  await page.goto("/account/delete");
  await expect(page.getByText("Sign in first")).toBeVisible();
});
