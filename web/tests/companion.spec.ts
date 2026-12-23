import { expect, test, type Page } from "@playwright/test";
import { enterWorld, guard, tap } from "./journey";

const key = "alter.demo.v2";
const looks = ["Sprout", "Fold", "Orbit"];
const voices = [
  ["Warm encourager", "at your pace"], ["Quiet observer", "little things"], ["Playful sidekick", "legwork"],
  ["Straight shooter", "what fits"], ["Curious explorer", "somewhere unexpected"], ["Practical planner", "check the details"],
];
const stored = (page: Page) => page.evaluate(k => JSON.parse(localStorage.getItem(k)!), key);
const settings = (page: Page) => page.evaluate("openCompanionSettings()");
const dialog = (page: Page) => page.getByRole("dialog");
// A selected choice also shows a tick, so match the start of the label.
const pressed = (page: Page, name: string) => page.getByRole("button", { name: new RegExp("^" + name) });

async function fits(page: Page) {
  expect(await page.evaluate(() => {
    const open = document.querySelector("dialog[open]") ?? document.querySelector("#stage section")!;
    return Math.max(document.documentElement.scrollWidth - innerWidth, open.scrollWidth - open.clientWidth);
  })).toBeLessThanOrEqual(0);
}

/** Skips the questions and stops at the companion introduction. */
async function meet(page: Page) {
  await page.goto("/");
  await tap(page, "Start personality check");
  for (let i = 0; i < 3; i++) await tap(page, "Skip this question");
  await tap(page, "Skip for now");
  await tap(page, "Meet your companion");
}

for (const width of [320, 390, 1440]) {
  test(`every personality previews on every look at ${width}px`, async ({ page, isMobile }) => {
    test.skip(isMobile === (width === 1440), "covered by the other project");
    await page.setViewportSize({ width, height: 844 });
    const clean = await guard(page);
    await meet(page);
    await tap(page, "Change my look or personality");
    await expect(page.locator("select")).toHaveCount(0);
    for (const look of looks) {
      await pressed(page, look).click();
      for (const [voice, line] of voices) {
        await pressed(page, voice).click();
        await expect(page.locator("#sample")).toContainText(line);
        await expect(pressed(page, look)).toHaveAttribute("aria-pressed", "true");
      }
    }
    await fits(page);
    await tap(page, "That feels right");
    await expect(page.getByText("Your companion · Practical planner")).toBeVisible();
    await expect(page.locator("#stage .pet")).toHaveAttribute("aria-label", "Orbit");
    clean();
  });
}

test("a blank name is rejected with a visible message", async ({ page }) => {
  await meet(page);
  await tap(page, "Give me a name");
  const field = page.getByLabel("Agent name");
  await expect(field).toHaveValue("");
  for (const blank of ["", "    ", "\u200b\u200d"]) {
    await field.fill(blank);
    await tap(page, "That’s your name");
    await expect(page.locator("#name-error")).toHaveText(/Type at least one letter/);
    await expect(field).toBeFocused();
  }
  await field.fill("  Milo ");
  await expect(page.locator("#name-error")).toBeEmpty();
  await tap(page, "That’s your name");
  await expect(page.getByRole("heading", { name: "I’m Milo!" })).toBeVisible();
});

test("a reload keeps the choices and resumes at the unfinished step", async ({ page }) => {
  const clean = await guard(page);
  await meet(page);
  await page.reload();
  await expect(page.getByText(/in this browser only\. Next up: meeting your companion/)).toBeVisible();
  await tap(page, "Continue setup");
  await tap(page, "Change my look or personality");
  await pressed(page, "Fold").click();
  await pressed(page, "Straight shooter").click();
  await tap(page, "That feels right");
  await tap(page, "Give me a name");
  await page.getByLabel("Agent name").fill("<b>Bo</b>");
  await tap(page, "That’s your name");
  // Nothing was answered, so the privacy review has no settings to keep.
  await tap(page, "Continue");
  await tap(page, "Find a sketching buddy");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Welcome back" })).toBeVisible();
  await expect(page.locator("#stage b")).toHaveCount(0);
  await tap(page, "Continue with <b>Bo</b>");
  await expect(page.locator(".plan-card")).toContainText("Find a sketching buddy");
  expect(await stored(page)).toMatchObject({ look: 1, voice: 3, goal: 2, entered: false });
  clean();
});

test("the World companion can be renamed and restyled, and reload keeps it", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await expect(page.locator("#terrain canvas")).toBeAttached();
  const before = await stored(page);
  await settings(page);
  await fits(page);
  await dialog(page).getByLabel("Companion name").fill("   ");
  await tap(page, "Save changes");
  await expect(page.locator("#name-error")).toHaveText(/Type at least one letter/);
  expect((await stored(page)).name).toBe("Milo");
  await dialog(page).getByLabel("Companion name").fill("Juno");
  await pressed(page, "Orbit").click();
  await pressed(page, "Playful sidekick").click();
  await expect(page.locator("#new-sample")).toContainText("legwork");
  await tap(page, "Save changes");
  await expect(dialog(page)).toBeHidden();
  await expect(page.getByRole("button", { name: "Follow Juno" })).toBeVisible();
  await expect(page.locator("#traveler svg")).toHaveAttribute("aria-label", "Orbit");
  // Only the companion changed. Facts, plan and permissions are the same.
  expect(await stored(page)).toEqual({ ...before, name: "Juno", look: 2, voice: 2 });

  // Closing without saving changes nothing.
  await settings(page);
  await pressed(page, "Sprout").click();
  await tap(page, "Close without saving");
  expect((await stored(page)).look).toBe(2);

  await page.reload();
  await expect(page.getByRole("heading", { name: "Welcome back, Bill" })).toBeVisible();
  await tap(page, "Continue with Juno");
  await expect(page.getByRole("button", { name: "Follow Juno" })).toBeVisible();
  await expect(page.locator("#traveler svg")).toHaveAttribute("aria-label", "Orbit");
  clean();
});

test("saved notes survive a reload and the notebook leads to the companion settings", async ({ page }) => {
  await enterWorld(page);
  await tap(page, "Notebook");
  await expect(dialog(page)).toContainText("stay in this browser until you choose Restart");
  await page.getByLabel("What I remember about you").fill("I <i>love</i> rain.");
  await tap(page, "Save, then change my name or look");
  await expect(dialog(page).getByRole("heading", { name: "Change Milo" })).toBeVisible();
  await page.reload();
  await tap(page, "Continue with Milo");
  await tap(page, "Notebook");
  await expect(page.getByLabel("What I remember about you")).toHaveValue("I <i>love</i> rain.");
});

test("Restart and Start over ask before deleting", async ({ page }) => {
  await enterWorld(page);
  await tap(page, "Restart");
  await expect(dialog(page)).toContainText("deletes your name, answers, private notes");
  await tap(page, "Keep everything");
  expect((await stored(page)).name).toBe("Milo");
  await page.reload();
  await tap(page, "Start over");
  await tap(page, "Delete and restart");
  await expect(page.getByRole("button", { name: "Start personality check" })).toBeVisible();
  expect(await stored(page)).toBeNull();
});

test("damaged or old data is ignored", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  const good = await stored(page);
  const bad = ["{", "null", "[]", "7", ...[
    { look: 9 }, { voice: "1" }, { pace: 1.5 }, { goal: -2 }, { name: "x".repeat(25) }, { name: " " },
    { summary: ["<img src=x onerror=alert(1)>"] }, { time: -1 }, { entered: "yes" }, { step: 99 }, { human: null },
  ].map(change => JSON.stringify({ ...good, ...change }))];
  const read = (value: string) => page.evaluate(([k, v]) => {
    localStorage.setItem(k, v);
    return (window as unknown as { loadDemo(): unknown }).loadDemo();
  }, [key, value]);
  expect(await read(JSON.stringify(good))).toMatchObject({ name: "Milo" });
  for (const value of bad) expect(await read(value), value).toBeNull();
  await page.reload();
  await expect(page.getByRole("button", { name: "Start personality check" })).toBeVisible();
  const discovery = { found: true, status: "saved", asked: ["time"], trip: "0:0", previous: "new" };
  await page.evaluate(([k, v]) => localStorage.setItem(k, v), [key, JSON.stringify({ ...good, discovery })]);
  await page.reload();
  await tap(page, "Continue with Milo");
  expect((await stored(page)).discovery).toEqual(discovery);
  // A damaged discovery is dropped without losing the other choices.
  await page.evaluate(([k, v]) => localStorage.setItem(k, v),
    [key, JSON.stringify({ ...good, discovery: { found: true, status: "<b>", asked: 4 }, privacy: { a: {} } })]);
  await page.reload();
  await tap(page, "Continue with Milo");
  expect(await stored(page)).toMatchObject({ name: "Milo", privacy: null, discovery: { found: false, status: "new" } });
  clean();
});

test("the demo works when storage is blocked", async ({ page }) => {
  const clean = await guard(page);
  await page.addInitScript(() => Object.defineProperty(window, "localStorage", {
    get() { throw new DOMException("blocked", "SecurityError"); },
  }));
  await enterWorld(page);
  await tap(page, "Notebook");
  await expect(dialog(page)).toContainText("This browser is blocking storage");
  await tap(page, "Close");
  await tap(page, "Restart");
  await expect(dialog(page)).toContainText("Delete everything and restart?");
  await tap(page, "Delete and restart");
  await expect(page.getByRole("button", { name: "Start personality check" })).toBeVisible();
  clean();
});
