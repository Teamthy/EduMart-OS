import { expect, test, type APIRequestContext } from "@playwright/test";
import { PASSWORD, signOut, signUpStudent } from "./helpers";

// The local stack's mail catcher (docker compose service `mailpit`).
const MAILPIT = process.env.MAILPIT_URL ?? "http://localhost:8025";
const NEW_PASSWORD = "staple-battery-horse";
test.describe.configure({ timeout: 90_000 });

/** The link in the newest email sent to this address, or null when the mail catcher is not there. */
async function linkFromEmail(request: APIRequestContext, to: string): Promise<string | null> {
  for (let i = 0; i < 40; i++) {
    let res;
    try {
      res = await request.get(`${MAILPIT}/api/v1/search`, { params: { query: `to:"${to}"` } });
    } catch {
      return null;
    }
    if (!res.ok()) return null;
    const { messages } = (await res.json()) as { messages: { ID: string }[] };
    if (messages[0]) {
      const message = (await (await request.get(`${MAILPIT}/api/v1/message/${messages[0].ID}`)).json()) as { Text: string; HTML: string };
      const link = /https?:\/\/[^\s"'<>)]+\/verify\?[^\s"'<>)]+/.exec(`${message.Text}\n${message.HTML}`)?.[0];
      if (link) return link.replaceAll("&amp;", "&");
    }
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error(`no email with a link arrived for ${to}`);
}

test("a student who forgot their password gets a link by email and chooses a new one", async ({ page, request }, info) => {
  const email = await signUpStudent(page, `forgot-${info.project.name}`);
  await signOut(page);

  await page.goto("/sign-in");
  await page.getByRole("link", { name: "Forgot your password?" }).click();
  await expect(page.getByRole("heading", { name: "Forgot your password?" })).toBeVisible();
  await page.getByLabel("Email address").fill(email);
  await page.getByRole("button", { name: "Send the link" }).click();
  await expect(page.getByTestId("reset-sent")).toContainText(email);

  const link = await linkFromEmail(request, email);
  test.skip(link === null, "Needs the stack's mail catcher (docker compose service `mailpit`) to read the email.");

  // The link signs this browser in and lands on the page for the new password.
  await page.goto(link!);
  await expect(page).toHaveURL(/\/reset-password/);
  await page.getByLabel("New password").fill("short");
  await page.getByRole("button", { name: "Save and continue" }).click();
  await expect(page.getByRole("main").getByRole("alert")).toHaveText("Choose a password of at least 8 characters.");
  await page.getByLabel("New password").fill(NEW_PASSWORD);
  await page.getByRole("button", { name: "Save and continue" }).click();
  await expect(page).toHaveURL(/\/home$/);
  await signOut(page);

  // The old password no longer works; the new one does.
  await page.goto("/sign-in");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("main").getByRole("alert")).toHaveText("That email or password is not correct.");
  await page.getByLabel("Password").fill(NEW_PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/home$/);
});

test("the new-password page without a valid link says so and offers a new one", async ({ page }) => {
  await page.goto("/reset-password");
  await expect(page.getByTestId("reset-expired")).toBeVisible();
  await page.getByRole("link", { name: "Send a new link" }).click();
  await expect(page).toHaveURL(/\/forgot-password$/);

  // An address with no account gets the same answer as one with an account.
  await page.getByLabel("Email address").fill(`nobody-${Date.now()}@example.com`);
  await page.getByRole("button", { name: "Send the link" }).click();
  await expect(page.getByTestId("reset-sent")).toBeVisible();
});
