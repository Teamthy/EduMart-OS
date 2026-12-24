import { expect, test } from "@playwright/test";
import { answer, noSidewaysScroll, signUpStudent } from "./helpers";

test("the home screen and Progress fill in as a student practises", async ({ page }, info) => {
  await signUpStudent(page, `progress-${info.project.name}`);

  // First day: an invitation to start, no streak, nothing to show yet.
  const next = page.getByTestId("next-step");
  await expect(next.getByRole("heading", { name: "Your first 10 questions" })).toBeVisible();
  await expect(next.getByText("Start here")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No streak yet" })).toBeVisible();
  await expect(page.getByRole("link", { name: /Mock exam.*Not taken yet/ })).toBeVisible();
  await expect(page.getByRole("link", { name: /Progress.*Nothing yet/ })).toBeVisible();
  await expect(page.getByTestId("streak").getByRole("listitem")).toHaveCount(7);
  await noSidewaysScroll(page);

  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Progress" }).click();
  await expect(page.getByRole("heading", { name: "Your progress" })).toBeVisible();
  await expect(page.getByTestId("progress-empty")).toBeVisible();
  await expect(page.getByTestId("stats")).toHaveCount(0);

  // Five Mathematics questions, all answered A, left unfinished after the third.
  await page.getByTestId("next-step").getByRole("link", { name: "Start practice" }).click();
  await page.getByLabel("Subject").selectOption("mathematics");
  await page.getByRole("button", { name: "5", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  const setUrl = page.url();
  let correct = 0;
  for (let i = 1; i <= 3; i++) {
    await expect(page.getByRole("heading", { name: `Question ${i} of 5` })).toBeVisible();
    if (await answer(page, "A")) correct++;
    if (i < 3) await page.getByRole("button", { name: "Next question" }).click();
  }

  // Home now says to carry on, and today counts towards a streak.
  await page.goto("/home");
  await expect(next.getByRole("heading", { name: "2 questions left" })).toBeVisible();
  await expect(next.getByText(/Mathematics/)).toBeVisible();
  await expect(page.getByRole("heading", { name: "1-day streak" })).toBeVisible();
  await expect(page.getByText("Done for today")).toBeVisible();
  const accuracy = Math.round((correct / 3) * 100);
  await expect(page.getByRole("link", { name: new RegExp(`Progress.*${accuracy}% accuracy`) })).toBeVisible();
  await next.getByRole("link", { name: "Continue" }).click();
  await expect(page).toHaveURL(setUrl);
  await expect(page.getByRole("heading", { name: "Question 4 of 5" })).toBeVisible();
  for (let i = 4; i <= 5; i++) {
    if (await answer(page, "A")) correct++;
    await page.getByRole("button", { name: i === 5 ? "Finish and see result" : "Next question" }).click();
  }
  await expect(page.getByRole("heading", { name: "Practice complete" })).toBeVisible();

  // Progress shows the numbers the student just earned.
  await page.goto("/progress");
  const stats = page.getByTestId("stats");
  await expect(stats.getByText(`${Math.round((correct / 5) * 100)}%`)).toBeVisible();
  await expect(stats.getByText("Attempt", { exact: true })).toBeVisible();
  await expect(stats.getByText("1 day")).toBeVisible();
  await expect(page.getByText(`${correct} right of 5 answered.`)).toBeVisible();
  await expect(page.getByTestId("by-subject").getByText("Mathematics")).toBeVisible();
  await expect(page.getByTestId("by-subject").getByText("5 answered")).toBeVisible();
  await expect(page.getByTestId("weak-topics")).toBeVisible();
  await expect(page.getByTestId("mock-scores").getByRole("link", { name: "Take one" })).toBeVisible();
  await noSidewaysScroll(page);

  // Whatever is suggested next, taking it lands on something to do.
  const action = page.getByTestId("next-step").getByRole("button").or(page.getByTestId("next-step").getByRole("link"));
  await action.click();
  await expect(page).toHaveURL(/\/practice(\/[0-9a-f-]{36}|\?subject=[a-z-]+)?$/);
});
