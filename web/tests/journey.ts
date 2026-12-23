import { expect, type Page } from "@playwright/test";

export const tap = (page: Page, name: string | RegExp) =>
  page.getByRole("button", { name }).first().click();

/** Fails the test on any page error and blocks requests to other hosts. */
export async function guard(page: Page) {
  const problems: string[] = [];
  page.on("pageerror", error => problems.push(error.message));
  await page.route("**/*", route => {
    const url = new URL(route.request().url());
    if (["127.0.0.1", "localhost"].includes(url.hostname) || !url.protocol.startsWith("http")) {
      return route.continue();
    }
    problems.push("External request: " + url.origin);
    return route.abort();
  });
  return () => expect(problems).toEqual([]);
}

/** Completes onboarding with fixed answers and opens the World as "Milo". */
export async function enterWorld(page: Page, options: { time?: string; rhythm?: string } = {}) {
  await page.goto("/");
  await tap(page, "Start personality check");
  await tap(page, options.rhythm ?? "Just the two of us");
  await tap(page, "I ask a question");
  await tap(page, "A clear plan");
  await page.getByLabel("Your name").fill("Bill");
  await tap(page, "See my results");
  await tap(page, "Meet your companion");
  await tap(page, "Give me a name");
  await page.getByLabel("Agent name").fill("Milo");
  await tap(page, "That’s your name");
  await tap(page, "Keep these settings");
  await tap(page, "Find a beginner tennis partner");
  await tap(page, options.time ?? "Saturday mornings");
  await tap(page, "Enter the World");
  await expect(page.getByRole("navigation", { name: "Primary" })).toBeVisible();
}
