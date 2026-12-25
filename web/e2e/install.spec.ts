import { expect, test, type Page } from "@playwright/test";
import { answer, noSidewaysScroll, signUpStudent } from "./helpers";

/** Stands in for Chrome's own offer, which it does not make to a test browser. */
async function offer(page: Page) {
  await page.evaluate(() => {
    const event = Object.assign(new Event("beforeinstallprompt", { cancelable: true }), {
      prompt: async () => void ((window as unknown as { prompted: number }).prompted = 1),
      userChoice: Promise.resolve({ outcome: "accepted" }),
    });
    window.dispatchEvent(event);
  });
}

test("the home screen is offered only after some practice, and 'Not now' is respected", async ({ page }) => {
  await signUpStudent(page, "install");
  await offer(page);
  const invitation = page.getByRole("dialog", { name: "Add Edumart to your home screen" });
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await expect(invitation).toHaveCount(0);

  await page.goto("/practice?subject=biology");
  await expect(page.getByText("Loading topics…")).toHaveCount(0);
  await page.getByRole("button", { name: "Start practice" }).click();
  await answer(page, "A");

  await page.goto("/home");
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await offer(page);
  await expect(invitation).toBeVisible();
  await noSidewaysScroll(page);
  await invitation.getByRole("button", { name: "Not now" }).click();
  await expect(invitation).toHaveCount(0);

  await page.reload();
  await expect(page.getByRole("heading", { name: /^Hello/ })).toBeVisible();
  await offer(page);
  await page.waitForTimeout(500);
  await expect(invitation).toHaveCount(0);

  // Profile keeps the way to do it.
  await page.goto("/profile");
  await expect(page.getByRole("button", { name: "Sign out" })).toBeVisible();
  await offer(page);
  await page.getByRole("button", { name: "Add Edumart to your home screen" }).click();
  expect(await page.evaluate(() => (window as unknown as { prompted?: number }).prompted)).toBe(1);
});
