import { expect, test } from "@playwright/test";
import { accountId, answer, giveRoles, noSidewaysScroll, signIn, signOut, signUpStudent } from "./helpers";

const NEEDS_DB = "Needs docker to reach the stack's database to give an account the reviewer role.";
test.describe.configure({ timeout: 120_000 });

test("a student reports a question, a reviewer answers, and the student reads the answer", async ({ page }, info) => {
  const note = `The key looks wrong to me ${Date.now()}-${info.project.name}`;
  const reply = `Thank you, we checked it ${Date.now()}-${info.project.name}`;

  const student = await signUpStudent(page, `report-${info.project.name}`, "Tolu");
  await page.goto("/profile/reports");
  await expect(page.getByTestId("reports-empty")).toBeVisible();

  // Nothing to report until a question has been answered.
  await page.goto("/practice");
  await page.getByLabel("Subject").selectOption("mathematics");
  await page.getByRole("button", { name: "5", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page.getByRole("heading", { name: "Question 1 of 5" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Report a problem" })).toHaveCount(0);
  await answer(page, "A");

  await page.getByRole("button", { name: "Report a problem" }).click();
  const dialog = page.getByRole("dialog", { name: "Report a problem" });
  await dialog.getByRole("button", { name: "Send report" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Choose what is wrong.");
  await dialog.getByLabel("Something else").check();
  await dialog.getByRole("button", { name: "Send report" }).click();
  await expect(dialog.getByRole("alert")).toHaveText("Tell us what is wrong.");
  await dialog.getByLabel("The marked answer is wrong").check();
  await dialog.getByLabel(/Tell us more/).fill(note);
  await noSidewaysScroll(page);
  await dialog.getByRole("button", { name: "Send report" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByTestId("report-sent")).toContainText("A reviewer will look at it.");

  await page.getByTestId("report-sent").getByRole("link", { name: "See your reports" }).click();
  const mine = page.getByTestId("my-reports").getByRole("listitem");
  await expect(mine).toHaveCount(1);
  await expect(mine.first()).toContainText("Waiting for an answer");
  await expect(mine.first()).toContainText(note);
  await noSidewaysScroll(page);
  await signOut(page);

  // A reviewer finds it in the queue and answers.
  const reviewer = await signUpStudent(page, `report-rev-${info.project.name}`, "Rahila");
  test.skip(!giveRoles(await accountId(page), "reviewer"), NEEDS_DB);
  await page.goto("/admin");
  await expect(page.getByTestId("open-reports")).toBeVisible();
  await page.getByTestId("open-reports").getByRole("link", { name: "Open reports" }).click();
  await expect(page.getByRole("heading", { name: "Reports" })).toBeVisible();
  const card = page.getByTestId("reports").getByRole("listitem").filter({ hasText: note });
  // The queue is shared by every test run; page through it if this report is further down.
  for (let i = 0; i < 20 && (await card.count()) === 0; i++) {
    const more = page.getByRole("button", { name: "Load more" });
    if ((await more.count()) === 0) break;
    await more.click();
    await expect(more.or(card).first()).toBeVisible();
  }
  await expect(card).toContainText("Tolu");
  await expect(card).toContainText("The marked answer is wrong");
  await noSidewaysScroll(page);
  await card.getByRole("button", { name: "Answer" }).click();
  const answerDialog = page.getByRole("dialog", { name: "Answer this report" });
  await answerDialog.getByRole("button", { name: "Send answer" }).click();
  await expect(answerDialog.getByRole("alert")).toHaveText("Write a short answer for the student.");
  await answerDialog.getByLabel("The question is correct as it stands").check();
  await answerDialog.getByLabel("Your answer to the student").fill(reply);
  await answerDialog.getByRole("button", { name: "Send answer" }).click();
  await expect(answerDialog).toBeHidden();
  await expect(page.getByRole("status").filter({ hasText: "Answer sent to Tolu." })).toBeVisible();
  await expect(card).toHaveCount(0);
  await page.getByRole("button", { name: "No change" }).click();
  await expect(page.getByTestId("reports").getByRole("listitem").filter({ hasText: reply })).toContainText("Answered by Rahila");
  await signOut(page);
  void reviewer;

  // The student reads the answer.
  await signIn(page, student);
  await page.goto("/profile");
  await page.getByRole("link", { name: "Your reports" }).click();
  await expect(mine.first()).toContainText("No change needed");
  await expect(mine.first().getByTestId("report-answer")).toContainText(reply);
});
