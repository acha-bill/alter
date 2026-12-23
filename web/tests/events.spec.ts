import { expect, test, type Page } from "@playwright/test";
import fixture from "../../fixtures/v1/tennis.json";
import { enterWorld, guard, tap } from "./journey";

// Steps play in real time, so allow for a busy machine.
test.describe.configure({ timeout: 90_000 });

type Trip = { applied: string[]; ignored: { id: string | null; reason: string }[]; current: string | null; stopped: boolean };
const events = fixture.worldEvents;
const trip = (page: Page) => page.evaluate("worldEvents.state()") as Promise<Trip>;
const apply = (page: Page, event: unknown) =>
  page.evaluate(`worldEvents.apply(${JSON.stringify(event)})`) as Promise<Trip>;
const current = (page: Page) => page.evaluate("worldEvents.state().current") as Promise<string | null>;
const motion = (page: Page) => page.evaluate("lastMotion") as Promise<string>;
const sheet = (page: Page) => page.locator("#stage section");
const openTab = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Primary" }).getByRole("button", { name }).click();
const waiting = (page: Page) =>
  expect(page.getByRole("button", { name: "Come home and tell me" })).toBeVisible({ timeout: 15_000 });

/** Records every state the page passes through, including short ones. */
const record = (page: Page) => page.evaluate(`
  window.seen = [];
  setInterval(() => { const s = worldEvents.state().current; if (s && seen.at(-1) !== s) seen.push(s); }, 20);
`);

test("the fixture replays search, investigation and pause in order, then comes home", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await record(page);
  await tap(page, "Follow Milo");
  await expect(sheet(page)).toContainText("Simulated journey · Searching");
  expect(await motion(page)).toBe("walk");
  await tap(page, "Skip walk");
  await expect(sheet(page)).toContainText("saying hello");
  await expect(sheet(page)).toContainText("Simulated journey · Talking");
  await waiting(page);
  await expect(sheet(page)).toContainText("I’ve paused to check with you");
  expect(await motion(page)).toBe("idle");
  expect(await page.evaluate("discoveryState.found")).toBe(false);

  // The pause belongs to the user, so nothing moves on by itself.
  await page.waitForTimeout(3500);
  expect((await trip(page)).applied).toEqual(events.slice(0, 5).map(event => event.id));

  await tap(page, "Come home and tell me");
  await expect(sheet(page)).toContainText("Found someone");
  await tap(page, "Skip walk");
  await expect(page.getByRole("heading", { name: "I’m back, Bill!" })).toBeVisible();
  expect(await page.evaluate("seen")).toEqual(events.slice(1).map(event => event.state));
  expect(await trip(page)).toMatchObject({ applied: events.map(event => event.id), ignored: [] });
  await expect(page.locator(".partner")).toHaveCount(0);
  clean();
});

test("duplicate, early and unknown events change nothing", async ({ page }) => {
  await enterWorld(page);
  expect((await apply(page, events[3])).ignored).toEqual([{ id: "demo-e4", reason: "out of order" }]);
  await apply(page, events[0]);
  await apply(page, events[1]);
  await expect(sheet(page)).toContainText("Searching");
  await page.waitForTimeout(400);
  const before = await page.evaluate("x") as number;
  const again = await apply(page, events[1]);
  expect(again.applied).toEqual(["demo-e1", "demo-e2"]);
  expect(again.ignored.at(-1)).toEqual({ id: "demo-e2", reason: "duplicate" });
  expect(await page.evaluate("x")).toBeGreaterThanOrEqual(before);
  expect(await page.evaluate("mode")).toBe("moving");

  expect((await apply(page, { ...events[2], id: "demo-e99" })).ignored.at(-1)?.reason).toBe("unknown");
  expect((await apply(page, { ...events[2], intentionId: "someone-else" })).ignored.at(-1)?.reason).toBe("unknown");
  expect((await apply(page, null)).ignored.at(-1)).toEqual({ id: null, reason: "unknown" });
  expect((await apply(page, events[6])).ignored.at(-1)?.reason).toBe("out of order");
  expect(await current(page)).toBe("search_started");

  // The next event may arrive before the walk ends. The agent is then already there.
  await apply(page, events[2]);
  expect(await page.evaluate("[x, y, mode]")).toEqual([1090, 397, "away"]);
  await expect(sheet(page)).toContainText("saying hello");
});

test("tapping the agents shows known facts and calling home keeps no discovery", async ({ page, isMobile }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await tap(page, "Follow Milo");
  await tap(page, "Skip walk");
  const talk = page.getByRole("button", { name: /See details of Milo and Daniel’s agent/ });
  await expect(talk).toContainText("Talking");
  // Tap the agents themselves, below the visible label.
  const box = (await page.locator("#traveler").boundingBox())!;
  const [px, py] = [box.x + box.width * 0.7, box.y + box.height * 0.7];
  if (isMobile) await page.touchscreen.tap(px, py);
  else await page.mouse.click(px, py);
  const dialog = page.getByRole("dialog", { name: "Milo is talking to Daniel’s agent" });
  await expect(dialog).toContainText("Known: You’re both free on Saturday mornings.");
  await expect(dialog).toContainText("Open: Still asking what Daniel is looking for.");
  await expect(dialog).not.toContainText("relaxed rallies");

  // Reading holds the step.
  await page.waitForTimeout(5000);
  expect(await current(page)).toBe("investigating");
  await dialog.getByRole("button", { name: "Back" }).click();
  await waiting(page);
  await talk.click();
  const paused = page.getByRole("dialog", { name: "Milo has paused with Daniel’s agent" });
  await expect(paused).toContainText("Known: He’s learning too and prefers relaxed rallies.");
  await expect(paused).toContainText("Open: I don’t know whether he’d like to play singles.");

  await paused.getByRole("button", { name: "Call Milo home" }).click();
  await expect(sheet(page)).toContainText("coming home without a discovery");
  await tap(page, "Skip walk");
  await expect(sheet(page)).toContainText("Home · Search stopped");
  expect(await page.evaluate("[discoveryState.found, mode, x, y]")).toEqual([false, "home", 420, 498]);
  // A late event cannot revive the stopped search.
  expect((await apply(page, events[5])).ignored.at(-1)?.reason).toBe("stopped");
  await openTab(page, "Discoveries");
  await expect(page.getByText("No discoveries yet")).toBeVisible();

  await openTab(page, "World");
  await tap(page, "Follow Milo");
  await expect(sheet(page)).toContainText("Searching");
  clean();
});

test("the agent can be called home in the middle of a walk", async ({ page }) => {
  await enterWorld(page);
  await tap(page, "Follow Milo");
  await expect.poll(() => page.evaluate("x")).toBeGreaterThan(500);
  await tap(page, "Call Milo home");
  // It turns round where it is and walks the rest without a jump.
  expect(await page.evaluate("x")).toBeGreaterThan(480);
  await expect(sheet(page)).toContainText("Home · Search stopped", { timeout: 10_000 });
  expect(await page.evaluate("[x, y, discoveryState.found]")).toEqual([420, 498, false]);
});

test("leaving the World ends the walk and holds the journey", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await tap(page, "Follow Milo");
  await openTab(page, "Agent");
  expect(await page.evaluate("[mode, x, y]")).toEqual(["away", 1090, 397]);
  await page.waitForTimeout(3500);
  expect(await current(page)).toBe("search_started");
  await expect(page.getByLabel("Message to Milo")).toBeVisible();
  await openTab(page, "World");
  await expect(sheet(page)).toContainText("saying hello");

  // Looking at a district holds the step too.
  await page.locator("#terrain").getByRole("button", { name: "The Arena", exact: true }).evaluate(el => (el as HTMLElement).click());
  await page.waitForTimeout(3500);
  await expect(sheet(page)).toContainText("District · 4 / 10");
  await tap(page, "Back to Milo");
  await waiting(page);

  await tap(page, "Come home and tell me");
  await expect(sheet(page)).toContainText("Heading home", { timeout: 10_000 });
  await openTab(page, "Discoveries");
  await expect(page.getByText("What Milo found")).toBeVisible();
  await openTab(page, "World");
  await expect(page.getByRole("heading", { name: "I’m back, Bill!" })).toBeVisible();
  clean();
});

test("double clicks run a step once", async ({ page }) => {
  await enterWorld(page);
  await page.getByRole("button", { name: "Follow Milo" }).dblclick();
  expect(await page.evaluate("mode")).toBe("moving");
  await page.getByRole("button", { name: "Skip walk" }).dblclick();
  expect(await current(page)).toBe("candidate_identified");
  await waiting(page);
  await page.getByRole("button", { name: "Come home and tell me" }).dblclick();
  expect(await trip(page)).toMatchObject({ current: "discovery_established", ignored: [] });
});

test("reduced motion shows every state without walking", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await enterWorld(page);
  await record(page);
  await page.evaluate("window.spots = new Set(); setInterval(() => spots.add(x), 10)");
  await tap(page, "Follow Milo");
  await waiting(page);
  await tap(page, "Come home and tell me");
  await expect(page.getByRole("heading", { name: "I’m back, Bill!" })).toBeVisible({ timeout: 10_000 });
  expect(await page.evaluate("seen")).toEqual(events.slice(1).map(event => event.state));
  expect(await page.evaluate("[...spots].sort()")).toEqual([1090, 420]);
});

for (const plan of [
  { goal: 1, person: "Maya", place: "The Café", at: [566, 722] },
  { goal: 2, person: "Sam", place: "The Studio", at: [970, 199] },
]) {
  test(`${plan.place} plan reuses the sequence with ${plan.person}, without WebGL`, async ({ page }) => {
    await page.addInitScript(() => {
      HTMLCanvasElement.prototype.getContext = () => null;
    });
    await enterWorld(page);
    await page.evaluate(`goal = ${plan.goal}; destination = plans[goal].site; home()`);
    await tap(page, "Follow Milo");
    await expect(sheet(page)).toContainText(plan.place);
    await tap(page, "Skip walk");
    await expect(sheet(page)).toContainText(`${plan.person}’s agent`);
    expect(await page.evaluate("[x, y]")).toEqual(plan.at);
    await expect(page.locator("#terrain canvas")).toHaveCount(0);
    await expect(page.locator(".partner")).toHaveCSS("opacity", "1");
    // The other agent never shares our agent's look.
    const looks = await page.evaluate("['#traveler', '.partner'].map(s => document.querySelector(s + ' use').getAttribute('href'))") as string[];
    expect(looks[0]).not.toBe(looks[1]);
    await waiting(page);
  });
}

for (const [width, height] of [[320, 568], [390, 844], [1440, 900]]) {
  test(`every step stays clear of the navigation at ${width} px`, async ({ page, isMobile }) => {
    test.skip(isMobile === width > 640, "one project per size");
    await page.setViewportSize({ width, height });
    await enterWorld(page);
    const clear = async (step: string) => {
      await expect.poll(() => current(page), { timeout: 10_000 }).toBe(step);
      await expect.poll(async () => {
        const panel = (await sheet(page).boundingBox())!;
        const nav = (await page.getByRole("navigation", { name: "Primary" }).boundingBox())!;
        const agent = (await page.locator("#traveler").boundingBox())!;
        return nav.y >= panel.y + panel.height && panel.x >= 0 && panel.x + panel.width <= width
          && (step === "search_started" || step === "discovery_ready" || agent.y + agent.height <= panel.y);
      }, step).toBe(true);
      if (process.env.SHOTS) {
        await page.waitForTimeout(700);
        await page.screenshot({ path: `${process.env.SHOTS}/${width}-${step}.png` });
      }
    };
    await tap(page, "Follow Milo");
    await clear("search_started");
    await tap(page, "Skip walk");
    for (const step of ["candidate_identified", "investigating", "waiting_for_information"]) await clear(step);
    await page.getByRole("button", { name: /See details/ }).click();
    const box = (await page.getByRole("dialog").boundingBox())!;
    expect(box.x >= 0 && box.x + box.width <= width && box.y >= 0 && box.y + box.height <= height).toBe(true);
    await expect(page.getByRole("dialog").getByRole("button", { name: "Call Milo home" })).toBeInViewport({ ratio: 1 });
    if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${width}-details.png` });
    await page.getByRole("dialog").getByRole("button", { name: "Back" }).click();
    await tap(page, "Come home and tell me");
    await clear("discovery_established");
    await clear("discovery_ready");
  });
}
