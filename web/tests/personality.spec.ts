import { expect, test } from "@playwright/test";
import { guard, tap } from "./journey";

test("personality check explains itself, skips, revises and keeps the edited summary", async ({ page }) => {
  const clean = await guard(page);
  await page.goto("/");
  await expect(page.getByText(/three quick questions about your personality.*match you with an AI companion/)).toBeVisible();
  await expect(page.locator("select")).toHaveCount(0);

  await tap(page, "Start personality check");
  await tap(page, "A small group");
  await expect(page.getByText("Personality check · 02 / 03")).toBeVisible();
  await tap(page, "Back");
  await tap(page, "Just the two of us");
  await tap(page, "Skip this question");
  await tap(page, "A clear plan");
  await tap(page, "Skip for now");

  await expect(page.getByRole("heading", { name: "The quiet adventurer" })).toBeVisible();
  const summary = page.locator("#reflection");
  await expect(summary).toContainText("get to know one person well");
  await expect(summary).toContainText("Knowing the plan helps you feel ready.");
  await expect(summary).not.toContainText("undefined");

  await tap(page, "Change this");
  await page.getByLabel("How would you describe yourself?").fill("I like <quiet> cafés & long walks.");
  await tap(page, "Save my words");
  await expect(summary).toHaveText("I like <quiet> cafés & long walks.");
  await tap(page, "Meet your companion");
  await tap(page, "Back");
  await expect(summary).toHaveText("I like <quiet> cafés & long walks.");
  clean();
});

test("skipping every question invents no traits", async ({ page }) => {
  await page.goto("/");
  await tap(page, "Start personality check");
  for (let i = 0; i < 3; i++) await tap(page, "Skip this question");
  await tap(page, "Skip for now");
  await expect(page.getByRole("heading", { name: "A fresh start" })).toBeVisible();
  await expect(page.locator("#reflection")).toHaveText(/^You skipped the questions/);
});
