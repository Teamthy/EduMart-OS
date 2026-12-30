import { expect, test } from "@playwright/test";
import { noSidewaysScroll } from "./helpers";

test("the home page quotes the prices the app charges", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByTestId("offer")).toHaveText("Start free with 20 questions a day and one mock exam. Top up from ₦200 when you want more. Points never expire.");
  const plans = page.locator("#plans");
  await expect(plans.getByText("A full mock exam").locator("xpath=following-sibling::dd")).toHaveText("50 points");
  await expect(page.getByText("Price to be announced")).toHaveCount(0);
  await noSidewaysScroll(page);
});
