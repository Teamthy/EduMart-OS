import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { expect, type Page } from "@playwright/test";

const repoRoot = fileURLToPath(new URL("../..", import.meta.url));
export const PASSWORD = "correct-horse-battery";

/**
 * Runs SQL against the stack's database: through docker compose from the repository root (how
 * CI and the README start it), else the container by its usual name. Returns false when there
 * is no docker to ask.
 */
export function sql(statement: string): boolean {
  const psql = ["psql", "-U", "postgres", "-d", "edumart", "-v", "ON_ERROR_STOP=1", "-c", statement];
  for (const args of [["compose", "exec", "-T", "db", ...psql], ["exec", "edumart-db-1", ...psql]]) {
    try {
      execFileSync("docker", args, { cwd: repoRoot, stdio: "pipe", timeout: 20_000 });
      return true;
    } catch {
      // Try the next way.
    }
  }
  return false;
}

/** Creates an account and completes setup for UTME, ending on the home screen. */
export async function signUpStudent(page: Page, label: string, firstName = "Ngozi") {
  const email = `e2e-${label}-${Date.now()}-${Math.floor(Math.random() * 1e6)}@example.com`;
  await page.goto("/sign-up");
  await page.getByLabel("First name").fill(firstName);
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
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

/** Signs out on this device, as the Profile page does. */
export async function signOut(page: Page) {
  await page.goto("/profile");
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/$/);
}

/** Signs in to an account made by signUpStudent. */
export async function signIn(page: Page, email: string) {
  await page.goto("/sign-in");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page).toHaveURL(/\/home$/);
}

/** The signed-in person's account ID, read from their Profile page. */
export async function accountId(page: Page): Promise<string> {
  await page.goto("/profile");
  const id = (await page.getByTestId("account-id").innerText()).trim();
  expect(id).toMatch(/^[0-9a-f-]{36}$/);
  return id;
}

/**
 * Gives an account staff roles straight in the database, the way the first admin is made
 * outside the tests (ADMIN_USER_IDS). Returns false when the database cannot be reached.
 */
export function giveRoles(profileId: string, ...roles: ("editor" | "reviewer" | "admin")[]): boolean {
  if (!/^[0-9a-f-]{36}$/.test(profileId)) throw new Error(`not an account ID: ${profileId}`);
  const values = roles.map((r) => `('${profileId}', '${r}')`).join(", ");
  return sql(`INSERT INTO roles (profile_id, role) VALUES ${values} ON CONFLICT DO NOTHING`);
}

/** Like `sql`, but a statement the database refuses fails the test instead of skipping it. */
function mustRun(statement: string): boolean {
  if (!sql("SELECT 1")) return false;
  if (!sql(statement)) throw new Error(`the database refused: ${statement}`);
  return true;
}

function checkId(profileId: string) {
  if (!/^[0-9a-f-]{36}$/.test(profileId)) throw new Error(`not an account ID: ${profileId}`);
}

/** Puts points in a wallet the way an adjustment does: a ledger entry and the balance together. */
export function givePoints(profileId: string, points: number): boolean {
  checkId(profileId);
  return mustRun(`WITH w AS (INSERT INTO wallets (profile_id, balance) VALUES ('${profileId}', ${points})
      ON CONFLICT (profile_id) DO UPDATE SET balance = wallets.balance + EXCLUDED.balance RETURNING profile_id, balance)
    SELECT 1 FROM w; INSERT INTO wallet_entries (profile_id, delta, balance_after, kind, note)
      SELECT profile_id, ${points}, balance, 'adjustment', 'given by a test' FROM wallets WHERE profile_id = '${profileId}'`);
}

/** Sets how many practice questions a student has been given today. */
export function setQuestionsServedToday(profileId: string, served: number): boolean {
  checkId(profileId);
  return mustRun(`INSERT INTO daily_usage (profile_id, day, questions_served) VALUES ('${profileId}', (now() AT TIME ZONE 'Africa/Lagos')::date, ${served})
    ON CONFLICT (profile_id, day) WHERE profile_id IS NOT NULL DO UPDATE SET questions_served = EXCLUDED.questions_served`);
}
