import { expect, test, type Page } from "@playwright/test";
import { enterWorld, guard, tap } from "./journey";

const back = (page: Page) =>
  expect(page.getByRole("heading", { name: "I’m back, Bill!" })).toBeVisible();

/** Walks the whole journey with real taps. */
async function followHome(page: Page) {
  await tap(page, "Follow Milo");
  await tap(page, "Skip walk");
  await page.getByRole("button", { name: "Come home and tell me" }).click({ timeout: 20_000 });
  await page.getByRole("button", { name: "Skip walk" }).click({ timeout: 20_000 });
  await back(page);
}

/** Opens the World with the update already home. The illustrated map keeps these tests light. */
async function openUpdate(page: Page) {
  await page.route("**/pixi.js", route => route.fulfill({ status: 404 }));
  await enterWorld(page);
  await page.evaluate("demoFixture.worldEvents.forEach(event => worldEvents.apply(event)); finishTrip()");
  await back(page);
}

const sheet = (page: Page) => page.locator("#stage section");
const facts = (page: Page) => page.locator(".discovery-facts").innerText();
const openTab = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Primary" }).getByRole("button", { name }).click();

test("all six voices show the same facts with different wording", async ({ page }) => {
  const clean = await guard(page);
  await openUpdate(page);
  const expected = await facts(page);
  expect(expected).toContain("You’re both free on Saturday mornings.");
  const wording = new Set<string>();
  for (let voice = 0; voice < 6; voice++) {
    await page.evaluate(`voice = ${voice}; feedback()`);
    expect(await facts(page)).toBe(expected);
    await expect(sheet(page)).toContainText("The plan: play tennis on Saturday mornings.");
    await expect(sheet(page)).toContainText("No one has been contacted.");
    wording.add(await page.locator(".discovery-close").innerText());
  }
  expect(wording.size).toBe(6);
  clean();
});

test("the update reflects the stated meeting preference and invents none", async ({ page }) => {
  await openUpdate(page);
  const fits = page.locator(".discovery-fits"), unknown = page.locator(".discovery-unknown");
  await expect(unknown).toContainText("You prefer one-on-one. I don’t know whether he’d like to play singles.");

  await page.evaluate("pace = 1; feedback()");
  await expect(unknown).toContainText("You prefer a small group. I’ve only found one person.");
  await tap(page, "Ask a follow-up");
  await tap(page, "Is there a small group?");
  await expect(page.getByRole("status")).toContainText("doesn’t match your preference");

  await page.evaluate("pace = 2; feedback()");
  await expect(fits).toContainText("You’re open to one-on-one or a small group.");

  await page.evaluate("pace = -1; feedback()");
  await expect(unknown).toContainText("I don’t have a meeting preference from you.");
  await expect(sheet(page)).not.toContainText("You prefer");
});

test("Discoveries stays empty until the agent is home, then tracks save, pass and undo", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await openTab(page, "Discoveries");
  await expect(page.getByRole("heading", { name: "No discoveries yet" })).toBeVisible();
  await expect(sheet(page)).not.toContainText("Daniel");
  await tap(page, "Go to the World");
  await followHome(page);

  const status = page.locator(".discovery-status");
  await openTab(page, "Discoveries");
  await expect(status).toHaveText("New");
  await tap(page, "Open this discovery");
  await sheet(page).getByRole("button", { name: "Save", exact: true }).click();
  await expect(sheet(page)).toContainText("No one has been contacted.");
  await tap(page, "See it in Discoveries");
  await expect(status).toHaveText("Saved");

  await tap(page, "Open this discovery");
  await sheet(page).getByRole("button", { name: "Pass", exact: true }).click();
  await expect(sheet(page)).toContainText("No one has been contacted.");
  await tap(page, "See it in Discoveries");
  await expect(status).toHaveText("Passed");
  await tap(page, "Undo pass");
  await expect(status).toHaveText("Saved");
  clean();
});

test("follow-ups are answered from the facts and an introduction is never accepted", async ({ page }) => {
  const clean = await guard(page);
  await openUpdate(page);
  await tap(page, "Ask a follow-up");
  await tap(page, "When could we meet?");
  await expect(page.getByRole("status")).toContainText("You’re both free on Saturday mornings.");
  await tap(page, "Where would we meet?");
  await expect(page.getByRole("status")).toContainText("I don’t know which court works for him. I’d need to ask Daniel");
  await expect(sheet(page)).toContainText("No one has been contacted.");
  await openTab(page, "Discoveries");
  await expect(page.locator(".discovery-status")).toHaveText("Follow-up asked");

  await tap(page, "Open this discovery");
  await tap(page, "Ask for an introduction");
  await expect(sheet(page)).toContainText("A chat opens only if you both agree.");
  await expect(sheet(page)).toContainText("no request is sent");
  await expect(sheet(page)).not.toContainText(/accepted|said yes/i);
  await tap(page, "See it in Discoveries");
  await expect(page.locator(".discovery-status")).toHaveText("Waiting for mutual consent in this demo");

  // Passing withdraws the request, and undoing the pass does not send it again.
  await tap(page, "Open this discovery");
  await sheet(page).getByRole("button", { name: "Pass", exact: true }).click();
  await tap(page, "Undo pass");
  await expect(page.locator(".discovery-status")).toHaveText("Follow-up asked");
  clean();
});

test("names chosen by the user are shown as text", async ({ page }) => {
  const clean = await guard(page);
  await openUpdate(page);
  await page.evaluate("name = '<b>Mi</b>'; human = '<img src=x>'; feedback()");
  await expect(page.getByRole("heading", { name: "I’m back, <img src=x>!" })).toBeVisible();
  await openTab(page, "Discoveries");
  await expect(page.getByRole("heading", { name: "What <b>Mi</b> found" })).toBeVisible();
  clean();
});

for (const [width, height] of [[320, 568], [390, 844], [1440, 900]]) {
  test(`actions and agent stay visible at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await openUpdate(page);
    await page.emulateMedia({ reducedMotion: "reduce" });
    // The mismatch text is among the longest updates.
    await page.evaluate("pace = 1; feedback()");
    const nav = (await page.getByRole("navigation", { name: "Primary" }).boundingBox())!;
    const panel = (await sheet(page).boundingBox())!;
    expect(panel.y + panel.height).toBeLessThanOrEqual(nav.y);
    expect(panel.x).toBeGreaterThanOrEqual(0);
    expect(panel.x + panel.width).toBeLessThanOrEqual(width);
    for (const name of [/^Ask for an introduction/, /^Save$/, /^Pass$/, /^Ask a follow-up$/]) {
      const box = (await sheet(page).getByRole("button", { name }).boundingBox())!;
      expect(box.height, String(name)).toBeGreaterThanOrEqual(44);
      expect(box.y, String(name)).toBeGreaterThanOrEqual(panel.y);
      expect(box.y + box.height, String(name)).toBeLessThanOrEqual(panel.y + panel.height);
    }
    const agent = (await page.locator("#traveler").boundingBox())!;
    expect(agent.y + agent.height / 2).toBeLessThan(panel.y);
    expect(await sheet(page).evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
  });
}

test("after a reload, Home points to the discovery instead of an unstarted search", async ({ page }) => {
  await openUpdate(page);
  await expect(page.getByText("Simulation · No one contacted")).toBeInViewport();
  await tap(page, "Save");
  await page.reload();
  await tap(page, "Continue with Milo");
  await expect(page.locator("#stage")).toContainText("I already found Daniel for this plan (Saved).");
  await tap(page, "Open my discovery");
  await expect(page.locator(".discovery-status")).toHaveText("Saved");
  await expect(page.locator(".discovery-fits")).toContainText("You’re both free on Saturday mornings.");
});
