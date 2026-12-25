import { expect, test } from "@playwright/test";
import { answer, noSidewaysScroll, signUpStudent } from "./helpers";

test("a student practises a set, sees explanations, finishes, and gets the missed question back", async ({ page }, info) => {
  await signUpStudent(page, `practice-${info.project.name}`);
  await page.getByTestId("next-step").getByRole("link", { name: "Start practice" }).click();
  await expect(page).toHaveURL(/\/practice$/);

  // Build a three-question Mathematics set from one topic.
  await page.getByLabel("Subject").selectOption("mathematics");
  await page.getByLabel(/Geometry and Trigonometry/i).check();
  await page.getByRole("button", { name: "5", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  const setUrl = page.url();

  // No tab bar on the practice screen, and nothing about the answer before answering.
  await expect(page.getByRole("navigation", { name: "Main" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: /Question 1 of \d/ })).toBeVisible();
  await expect(page.getByText("Sample question")).toBeVisible();
  await expect(page.getByTestId("feedback")).toHaveCount(0);
  await expect(page.getByText("Correct answer")).toHaveCount(0);
  await noSidewaysScroll(page);

  // Answer every question with A; some will be wrong.
  const total = Number((await page.getByRole("heading", { name: /Question 1 of/ }).innerText()).split(" of ")[1]);
  let correct = 0;
  let sawFormula = false;
  let sawImage = false;
  for (let i = 1; i <= total; i++) {
    await expect(page.getByRole("heading", { name: `Question ${i} of ${total}` })).toBeVisible();
    if ((await page.locator("main img").count()) > 0) {
      sawImage = true;
      await expect(page.locator("main img")).toHaveJSProperty("complete", true);
      expect(await page.locator("main img").evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0);
      await expect(page.locator("main img")).toHaveAttribute("alt", /triangle/i);
    }
    if (await answer(page, "A")) correct++;
    await expect(page.getByText("✓ Correct answer")).toBeVisible();
    // Formulas are typeset, not shown as source.
    if ((await page.locator("main .katex").count()) > 0) sawFormula = true;
    await expect(page.getByTestId("stem")).not.toContainText("\\frac");
    await noSidewaysScroll(page);

    if (i === 1) {
      // Leaving and coming back resumes at the next unanswered question.
      await page.goto("/practice");
      await expect(page.getByRole("link", { name: /Mathematics.*1 of/ })).toBeVisible();
      await page.getByRole("link", { name: /Mathematics.*1 of/ }).click();
      await expect(page).toHaveURL(setUrl);
      await expect(page.getByRole("heading", { name: `Question ${Math.min(2, total)} of ${total}` })).toBeVisible();
      if (total > 1) continue;
    }
    await page.getByRole("button", { name: i === total ? "Finish and see result" : "Next question" }).click();
  }
  expect(sawFormula).toBe(true);
  expect(sawImage).toBe(true);
  expect(correct).toBeLessThan(total); // "always A" cannot be right every time in this topic

  await expect(page.getByRole("heading", { name: "Practice complete" })).toBeVisible();
  await expect(page.getByTestId("score")).toHaveText(`${correct} / ${total}`);
  await expect(page.getByText("Geometry and Trigonometry")).toBeVisible();

  // Review shows the answers again but accepts no new ones.
  await page.getByRole("button", { name: "Review the questions" }).click();
  await expect(page.getByTestId("feedback")).toBeVisible();
  await expect(page.getByRole("button", { name: "Check answer" })).toHaveCount(0);

  // The questions answered wrongly are waiting in the missed bank.
  await page.goto("/practice?subject=mathematics");
  await expect(page.getByText(`${total - correct} waiting`)).toBeVisible();
  await page.getByLabel(/Questions I missed/).check();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page.getByRole("heading", { name: `Question 1 of ${total - correct}` })).toBeVisible();
});

test("a saved question can be practised again", async ({ page }, info) => {
  await signUpStudent(page, `save-${info.project.name}`);
  await page.goto("/practice?subject=biology");
  await page.getByRole("button", { name: "5", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  await page.getByRole("button", { name: "Save this question" }).click();
  await expect(page.getByRole("button", { name: "Remove from saved questions" })).toHaveAttribute("aria-pressed", "true");
  const stem = await page.getByTestId("stem").innerText();

  await page.goto("/practice?subject=biology");
  await expect(page.getByText("1 saved")).toBeVisible();
  await page.getByLabel(/Saved questions/).check();
  await page.getByRole("button", { name: "Start practice" }).click();
  await expect(page.getByRole("heading", { name: "Question 1 of 1" })).toBeVisible();
  await expect(page.getByTestId("stem")).toHaveText(stem);
});

test("passages and right-to-left text render correctly", async ({ page }, info) => {
  await signUpStudent(page, `content-${info.project.name}`);

  // English: three questions share one passage and stay together.
  await page.goto("/practice?subject=english-language");
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  let withPassage = 0;
  for (let i = 1; i <= 10; i++) {
    await expect(page.getByRole("heading", { name: `Question ${i} of 10` })).toBeVisible();
    if ((await page.getByTestId("passage").count()) > 0) {
      withPassage++;
      expect((await page.getByTestId("passage").innerText()).length).toBeGreaterThan(200);
    }
    if (i < 10) await page.getByRole("button", { name: "Skip" }).click();
  }
  expect(withPassage).toBe(3);

  // Arabic: Arabic-script options are marked right-to-left and laid out that way.
  await page.goto("/practice?subject=arabic");
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  let rtl = 0;
  for (let i = 1; i <= 10; i++) {
    await expect(page.getByRole("heading", { name: `Question ${i} of 10` })).toBeVisible();
    const options = page.locator('label [lang="ar"][dir="rtl"]');
    const n = await options.count();
    rtl += n;
    if (n > 0) {
      expect(await options.first().evaluate((el) => getComputedStyle(el).direction)).toBe("rtl");
      expect(await options.first().innerText()).toMatch(/[\u0600-\u06FF]/);
    }
    if (i < 10) await page.getByRole("button", { name: "Skip" }).click();
  }
  expect(rtl).toBeGreaterThan(0);
  await noSidewaysScroll(page);
});

// A student of its own: the two sets above use up a free student's questions for the day.
test("diacritics render correctly", async ({ page }, info) => {
  await signUpStudent(page, `diacritics-${info.project.name}`);

  // Yoruba: letters with dots below and tone marks arrive intact.
  await page.goto("/practice?subject=yoruba");
  await page.getByRole("button", { name: "10", exact: true }).click();
  await page.getByRole("button", { name: "Start practice" }).click();
  let text = "";
  for (let i = 1; i <= 10; i++) {
    await expect(page.getByRole("heading", { name: `Question ${i} of 10` })).toBeVisible();
    text += await page.locator("main").innerText();
    if (i < 10) await page.getByRole("button", { name: "Skip" }).click();
  }
  expect(text.normalize("NFC")).toMatch(/[ẹọṣ]/);
});

test("a visitor tries a free set, then signs up and keeps the result", async ({ page }, info) => {
  await page.goto("/exams/utme/chemistry");
  await page.getByRole("link", { name: "Try 10 questions free" }).click();
  await expect(page).toHaveURL(/\/practice\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: "Question 1 of 10" })).toBeVisible();
  // Guests cannot save questions.
  await expect(page.getByRole("button", { name: "Save this question" })).toHaveCount(0);

  let correct = 0;
  for (let i = 1; i <= 10; i++) {
    if (await answer(page, "B")) correct++;
    await page.getByRole("button", { name: i === 10 ? "Finish and see result" : "Next question" }).click();
  }
  await expect(page.getByTestId("score")).toHaveText(`${correct} / 10`);
  await expect(page.getByRole("heading", { name: "Keep this result" })).toBeVisible();

  // A second free set is refused.
  await page.goto("/try/utme/physics");
  await expect(page.getByRole("heading", { name: "You have used your free set" })).toBeVisible();

  // Signing up in the same session moves the set, and its wrong answers, into the account.
  await signUpStudent(page, `guest-${info.project.name}`, "Tunde");
  await page.goto("/practice?subject=chemistry");
  await expect(page.getByText(`${10 - correct} waiting`)).toBeVisible();
});
