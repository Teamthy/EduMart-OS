import { expect, test } from "@playwright/test";

test("a new student can sign up, finish setup and see the seeded subjects", async ({ page }, testInfo) => {
  const email = `e2e-${testInfo.project.name}-${Date.now()}@example.com`;

  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Practise today. Walk in ready.");
  await page.getByRole("navigation", { name: "Account" }).getByRole("link", { name: "Create account" }).click();

  await page.getByLabel("First name").fill("Ngozi");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill("correct-horse-battery");
  // The password can be shown to check it, and hidden again.
  await expect(page.getByLabel("Password")).toHaveAttribute("type", "password");
  await page.getByRole("button", { name: "Show password" }).click();
  await expect(page.getByLabel("Password")).toHaveAttribute("type", "text");
  await expect(page.getByLabel("Password")).toHaveValue("correct-horse-battery");
  await page.getByRole("button", { name: "Hide password" }).click();
  await expect(page.getByLabel("Password")).toHaveAttribute("type", "password");
  await page.getByRole("button", { name: "Create account" }).click();

  // A new account must finish setup before it reaches the app.
  await expect(page).toHaveURL(/\/welcome$/);
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("Choose the exam you are preparing for.")).toBeVisible();

  await page.getByLabel("UTME").check();
  await page.getByRole("group", { name: "Are you under 18?" }).getByLabel("Yes").check();
  await page.getByLabel(/accept the/).check();
  await page.getByRole("button", { name: "Continue" }).click();
  await expect(page.getByText("A parent or guardian must agree before you continue.")).toBeVisible();

  await page.getByLabel("My parent or guardian has read this and agrees.").check();
  await page.getByRole("button", { name: "Continue" }).click();

  await expect(page).toHaveURL(/\/home$/);
  await expect(page.getByRole("heading", { name: "Hello, Ngozi" })).toBeVisible();
  const subjects = page.getByTestId("subject-list").getByRole("listitem");
  await expect(subjects).toHaveCount(25);
  await expect(subjects.filter({ hasText: "Use of English" })).toContainText("10 questions");

  // Bottom navigation is present and nothing overflows a 360 px screen.
  const nav = page.getByRole("navigation", { name: "Main" });
  for (const tab of ["Home", "Practice", "Mocks", "Progress", "Profile"]) {
    await expect(nav.getByRole("link", { name: tab })).toBeVisible();
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);

  // Signing out returns to the public site and the app is closed again.
  await nav.getByRole("link", { name: "Profile" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/$/);
  await page.goto("/home");
  await expect(page).toHaveURL(/\/sign-in$/);
});

test("public subject pages are server-rendered with topics", async ({ request }) => {
  const res = await request.get("/exams/utme/mathematics");
  expect(res.status()).toBe(200);
  const html = await res.text();
  expect(html).toContain("UTME Mathematics");
  expect(html).toContain("Topics");
  expect((await request.get("/exams/utme/not-a-subject")).status()).toBe(404);
});

test("the app is installable: manifest and icons are served", async ({ request }) => {
  const manifest = await (await request.get("/manifest.webmanifest")).json();
  expect(manifest.display).toBe("standalone");
  for (const icon of manifest.icons) {
    expect((await request.get(icon.src)).status()).toBe(200);
  }
});
