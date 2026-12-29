import { expect, test } from "@playwright/test";
import { answer, signUpStudent } from "./helpers";

test("pages carry the security headers, and nothing they need is blocked by them", async ({ page }) => {
  const blocked: string[] = [];
  page.on("console", (m) => {
    if (/Content Security Policy|violates the following/i.test(m.text())) blocked.push(m.text());
  });

  const home = (await page.goto("/"))!.headers();
  expect(home["content-security-policy"]).toContain("frame-ancestors 'none'");
  expect(home["content-security-policy"]).toContain("object-src 'none'");
  expect(home["strict-transport-security"]).toContain("max-age=");
  expect(home["x-content-type-options"]).toBe("nosniff");
  await page.goto("/exams");
  await signUpStudent(page, "headers");
  // Mathematics brings the formula typesetting and its fonts.
  await page.goto("/practice?subject=mathematics");
  await expect(page.getByText("Loading topics…")).toHaveCount(0);
  await page.getByRole("button", { name: "Start practice" }).click();
  await answer(page, "A");
  for (const path of ["/mocks", "/progress", "/profile", "/wallet", "/offline"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  }
  expect(blocked).toEqual([]);
});
