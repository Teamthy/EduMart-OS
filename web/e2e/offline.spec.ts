import { expect, test, type Page } from "@playwright/test";
import { answer, noSidewaysScroll, signUpStudent } from "./helpers";

// A top-up goes to the stand-in for Paystack: see docs/v1/PAYMENTS.md.

async function topUp(page: Page) {
  await page.goto("/wallet");
  await page.getByRole("button", { name: "₦200", exact: true }).click();
  await page.getByRole("button", { name: "Pay with Paystack" }).click();
  await page.getByRole("button", { name: /^Pay/ }).click();
  await expect(page.getByTestId("return")).toContainText("200 points");
}

const saved = (page: Page) => page.getByTestId("saved-set");

/** Downloads ten Biology questions. */
async function download(page: Page) {
  await page.goto("/offline");
  await page.getByTestId("download-option").filter({ hasText: "Biology · all topics" }).getByRole("button").click();
  await expect(page.getByRole("dialog").getByRole("heading", { name: "Download Biology · all topics?" })).toBeVisible();
  await expect(page.getByTestId("download-facts")).toContainText("About");
  await expect(page.getByTestId("download-facts")).toContainText("Free");
  await noSidewaysScroll(page);
  await page.getByRole("button", { name: /^Download \d/ }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(saved(page)).toHaveCount(1);
}

test("offline practice is locked until the first top-up", async ({ page }) => {
  await signUpStudent(page, "offline-locked");
  await page.goto("/practice");
  await page.getByRole("link", { name: "Offline practice" }).click();
  await expect(page.getByTestId("offline-locked")).toContainText("Offline practice opens with your first top-up");
  await expect(page.getByTestId("download-option")).toHaveCount(0);
  await noSidewaysScroll(page);
  await page.getByRole("link", { name: "Top up" }).click();
  await expect(page).toHaveURL(/\/wallet$/);
});

test("a paid student downloads a set, practises with no connection, and the results sync once", async ({ page, context }) => {
  await signUpStudent(page, "offline");
  await topUp(page);
  await download(page);

  const synced: { finished: boolean; answers: unknown[] }[] = [];
  page.on("request", (r) => {
    if (r.method() === "POST" && r.url().endsWith("/v1/sync/attempts")) synced.push(...r.postDataJSON().attempts);
  });

  await context.setOffline(true);
  await expect(page.getByTestId("no-connection")).toBeVisible();
  await saved(page).getByRole("button").click();
  await expect(page.getByText("Option A:")).toBeVisible();
  await answer(page, "A");
  // Saving and reporting a question need a connection.
  await expect(page.getByRole("button", { name: /Report/ })).toHaveCount(0);
  await page.getByRole("button", { name: "Next question" }).click();
  await answer(page, "B");
  await noSidewaysScroll(page);
  await page.getByRole("button", { name: /Leave practice/ }).click();

  await expect(page.getByTestId("waiting")).toHaveText("2 results waiting to sync");
  await expect(saved(page)).toContainText("2 of");

  // Back online it sends by itself, once, and the server counts the same two answers.
  const reply = page.waitForResponse((r) => r.request().method() === "POST" && r.url().endsWith("/v1/sync/attempts"));
  await context.setOffline(false);
  expect((await (await reply).json()).data[0]).toMatchObject({ outcome: "saved", answeredCount: 2 });
  await expect(page.getByTestId("no-connection")).toHaveCount(0);
  await expect(page.getByTestId("waiting")).toHaveCount(0);
  expect(synced.reduce((n, a) => n + a.answers.length, 0)).toBe(2);
});

test("removing a set keeps the student's right to it, and signing out clears the phone", async ({ page, context }) => {
  await signUpStudent(page, "offline-remove");
  await topUp(page);
  await download(page);
  await page.getByRole("button", { name: /^Remove Biology/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Remove" }).click();
  await expect(saved(page)).toHaveCount(0);
  await page.getByRole("button", { name: /^Get .*Biology · all topics/ }).first().click();
  await expect(saved(page)).toHaveCount(1);

  // An answer that cannot be sent stops the first sign-out, not the second.
  await saved(page).getByRole("button", { name: /Biology/ }).first().click();
  await context.route("**/v1/sync/attempts", (route) => route.abort());
  await answer(page, "A");
  await page.getByRole("button", { name: /Leave practice/ }).click();
  await page.goto("/profile");
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByText("1 offline answer has not been sent")).toBeVisible();
  await page.getByRole("button", { name: "Sign out anyway" }).click();
  await expect(page).toHaveURL(/\/$/);
  expect(await page.evaluate(async () => (await indexedDB.databases()).map((d) => d.name))).not.toContain("edumart-offline");
});

test("with no connection the app still opens, at the saved sets", async ({ page, context }) => {
  await signUpStudent(page, "offline-cold");
  expect(await page.evaluate(() => navigator.serviceWorker.getRegistrations().then((r) => r.length))).toBe(0);
  await topUp(page);
  await download(page);

  // Closed, and opened again with no connection.
  await page.close();
  await context.setOffline(true);
  const again = await context.newPage();
  await again.goto("/home");
  await expect(again.getByRole("heading", { name: "You are offline" })).toBeVisible();
  await saved(again).getByRole("button").click();
  await expect(again).toHaveURL(/\/offline\?set=/);
  await answer(again, "A");
  await again.getByRole("button", { name: /Leave practice/ }).click();
  await expect(again.getByTestId("waiting")).toHaveText("1 result waiting to sync");

  // No reply of the API, and so no answer, is in the service worker's cache.
  const cached = await again.evaluate(async () => (await Promise.all((await caches.keys()).map(async (k) => (await (await caches.open(k)).keys()).map((r) => new URL(r.url).pathname)))).flat());
  expect(cached.length).toBeGreaterThan(5);
  expect(cached.filter((path) => path !== "/offline" && !path.startsWith("/_next/static/"))).toEqual([]);

  // A page that could not be reached comes back by itself with the connection.
  await again.goto("/progress");
  await expect(again.getByRole("heading", { name: "You are offline" })).toBeVisible();
  await context.setOffline(false);
  await expect(again.getByRole("heading", { name: "Progress", level: 1 })).toBeVisible();
});
