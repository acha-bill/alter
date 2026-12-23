import { expect, test, type Page } from "@playwright/test";
import { enterWorld, guard, tap } from "./journey";

const key = "alter.demo.v2";
const request = "I’d like to learn tennis and make friends on Saturday mornings";
const defaults = { name: "private", summary: "private", meeting: "private", activity: "matching", availability: "matching" };
const stored = (page: Page) => page.evaluate(k => JSON.parse(localStorage.getItem(k)!), key);
const section = (page: Page) => page.locator("#stage section");
const row = (page: Page, name: string) => page.locator(`.privacy-row[data-key=${name}]`);
const line = (page: Page, name: string) => page.locator(`.plan-row[data-key=${name}]`);
const enter = (page: Page) => page.getByRole("button", { name: "Enter the World" });
const openTab = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Primary" }).getByRole("button", { name }).click();

async function setLevel(page: Page, detail: string, level: string) {
  await row(page, detail).getByRole("button", { name: /Change who can see/ }).click();
  await row(page, detail).getByRole("group").getByRole("button", { name: new RegExp("^" + level) }).click();
}
async function change(page: Page, detail: string, option: string) {
  await line(page, detail).getByRole("button", { name: /^Change/ }).click();
  // A selected choice also shows a tick, so match the start of the label.
  await line(page, detail).getByRole("button", { name: new RegExp("^" + option) }).click();
}
async function describe(page: Page, text: string) {
  await page.getByLabel("Or describe it in your own words").fill(text);
  await tap(page, "Make a plan");
}

/** Stops at the privacy review. Without answers, the visitor has given nothing. */
async function review(page: Page, answered = true) {
  await page.goto("/");
  await tap(page, "Start personality check");
  for (const answer of ["A small group", "I ask a question", "A clear plan"]) {
    await tap(page, answered ? answer : "Skip this question");
  }
  if (answered) {
    await page.getByLabel("Your name").fill("<b>Bill</b>");
    await tap(page, "See my results");
  } else await tap(page, "Skip for now");
  await tap(page, "Meet your companion");
  await tap(page, "Give me a name");
  await page.getByLabel("Agent name").fill("Milo");
  await tap(page, "That’s your name");
}
async function firstIntention(page: Page) {
  await review(page);
  await tap(page, "Keep these settings");
}

test("private defaults hold and a tennis request produces an editable plan", async ({ page }) => {
  const clean = await guard(page);
  await review(page);
  await expect(page.locator(".privacy-row")).toHaveCount(3);
  for (const detail of ["name", "summary", "meeting"]) await expect(row(page, detail)).toContainText("Private");
  await expect(row(page, "name")).toContainText("<b>Bill</b>");
  await expect(section(page)).toContainText("those start as Matching only");
  await expect(page.locator("select")).toHaveCount(0);
  await tap(page, "Keep these settings");
  expect((await stored(page)).privacy).toEqual(defaults);

  await describe(page, request);
  await expect(section(page)).toContainText(`You wrote: “${request}”`);
  await expect(line(page, "goal")).toContainText("Find a beginner tennis partner");
  await expect(line(page, "time")).toContainText("Saturday mornings");
  await expect(line(page, "meeting")).toContainText("A small group");
  await expect(row(page, "activity")).toContainText("Matching only");
  await expect(row(page, "availability")).toContainText("Matching only");
  await expect(enter(page)).toBeEnabled();

  await change(page, "goal", "Find a sketching buddy");
  await change(page, "time", "Sunday afternoons");
  await change(page, "meeting", "Just the two of us");
  await expect(line(page, "meeting").getByRole("button", { name: /^Change/ })).toBeFocused();
  await expect(page.locator(".plan-card").getByRole("status")).toContainText("Saved. How you like to meet: Just the two of us.");
  await setLevel(page, "activity", "Ask first");
  expect(await stored(page)).toMatchObject({ goal: 2, time: 2, pace: 0, privacy: { ...defaults, activity: "ask" } });
  await enter(page).click();
  await expect(section(page)).toContainText("The Studio. I’ll look for someone to sketch outdoors with on Sunday afternoons.");
  clean();
});

test("each level is explained, confirmed and kept after a reload", async ({ page }) => {
  await review(page);
  await row(page, "name").getByRole("button").click();
  const levels = row(page, "name").getByRole("group").getByRole("button");
  await expect(levels).toHaveCount(5);
  for (const text of ["Only you and I", "can’t see it", "you say yes", "tell those people", "leave it out"]) {
    await expect(levels.filter({ hasText: text })).toHaveCount(1);
  }
  await levels.filter({ hasText: "Ask first" }).click();
  await expect(page.locator(".privacy").getByRole("status")).toContainText("Saved. Your name: Ask first.");
  await expect(row(page, "name").getByRole("button")).toBeFocused();
  await page.reload();
  await expect(section(page)).toContainText("Next up: your privacy review");
  await tap(page, "Continue with Milo");
  await expect(row(page, "name")).toContainText("Ask first");
  await expect(row(page, "summary")).toContainText("Private");
});

test("the review lists nothing the visitor didn’t give", async ({ page }) => {
  await review(page, false);
  await expect(section(page)).toContainText("You haven’t told me anything about yourself");
  await expect(page.locator(".privacy-row")).toHaveCount(0);
  await tap(page, "Continue");
  await describe(page, "coffee");
  await expect(row(page, "meeting")).toHaveCount(0);
  await expect(line(page, "meeting")).toContainText("No preference");
});

test("missing and unclear details are asked for", async ({ page }) => {
  await firstIntention(page);
  for (const text of ["tennis please", "tennis at the weekend", "tennis on Saturday or Sunday mornings", "tennis, but not Saturday mornings"]) {
    await describe(page, text);
    await expect(line(page, "goal"), text).toContainText("beginner tennis");
    await expect(line(page, "time"), text).toContainText("Choose one");
    await expect(enter(page)).toBeDisabled();
    await tap(page, "Describe something else");
  }
  await tap(page, "Keep the current plan");
  await tap(page, "Weekday evenings");
  await expect(enter(page)).toBeEnabled();
});

test("unsupported requests are refused and the words stay in the field", async ({ page }) => {
  const clean = await guard(page);
  await firstIntention(page);
  const field = page.getByLabel("Or describe it in your own words");
  for (const [text, reply] of [
    ["", "Type what you’d like to do"],
    ["<img src=x onerror=alert(1)> chess", "I can’t look for that"],
    ["I play table tennis", "I can’t look for that"],
    ["I don’t like tennis", "I can’t look for that"],
    ["tennis or coffee", "beginner tennis and meeting over coffee. I can only look for one"],
    ["Coffee with a girlfriend", "I can’t help with dating"],
  ]) {
    await describe(page, text);
    await expect(page.locator("#request-error"), text).toContainText(reply);
    await expect(field).toHaveValue(text);
    expect((await stored(page)).goal).toBe(-1);
  }
  await describe(page, "sketching <img src=x onerror=alert(1)>");
  await expect(section(page)).toContainText("You wrote: “sketching <img src=x");
  await expect(section(page).locator("img")).toHaveCount(0);
  clean();
});

test("damaged privacy settings never become more open", async ({ page }) => {
  await enterWorld(page);
  const good = await stored(page);
  const read = (privacy: unknown) => page.evaluate(([k, v]) => {
    localStorage.setItem(k, v);
    return (window as unknown as { loadDemo(): { privacy: unknown } }).loadDemo().privacy;
  }, [key, JSON.stringify({ ...good, privacy })]);
  expect(await read({ name: "public", summary: "constructor", meeting: 1, activity: "ask", extra: "shareable" }))
    .toEqual({ ...defaults, activity: "ask" });
  for (const bad of [null, [], "shareable", { extra: "shareable" }]) expect(await read(bad)).toBeNull();
});

test("the Intentions tab changes the plan and discards the old discovery", async ({ page }) => {
  const clean = await guard(page);
  await page.route("**/pixi.js", route => route.fulfill({ status: 404 }));
  await enterWorld(page);
  await page.evaluate("demoFixture.worldEvents.forEach(event => worldEvents.apply(event)); finishTrip(); outcome(1)");
  await openTab(page, "Intentions");
  await expect(section(page)).toContainText("I found Daniel for this plan");
  await expect(page.locator(".privacy-row")).toHaveCount(5);
  await change(page, "time", "Saturday mornings");
  expect((await stored(page)).discovery.status).toBe("saved");
  await change(page, "time", "Weekday evenings");
  await expect(page.locator(".plan-card").getByRole("status")).toContainText("I removed the Daniel discovery");
  expect((await stored(page)).discovery).toEqual({ found: false, status: "new", asked: [], trip: "", previous: "new" });
  await openTab(page, "Discoveries");
  await expect(page.getByRole("heading", { name: "No discoveries yet" })).toBeVisible();
  await openTab(page, "Chats");
  await expect(section(page)).toContainText("only after you both agree");
  await openTab(page, "World");
  await expect(section(page)).toContainText("follow me to The Arena");
  expect(await page.evaluate("setPlan(0, 1)")).toBe(false);
  expect(await page.evaluate("setPlan(9, 1)")).toBe(false);
  clean();
});

test("closing a search detail pauses the search until it is allowed again", async ({ page }) => {
  await enterWorld(page);
  await openTab(page, "Intentions");
  await setLevel(page, "activity", "Private");
  await expect(page.locator(".privacy").getByRole("status")).toContainText("My search is paused because your activity is Private");
  await openTab(page, "World");
  await expect(section(page)).toContainText("Search paused");
  await page.evaluate("travel(false)");
  expect(await page.evaluate("worldEvents.state().current")).toBeNull();
  await tap(page, "Open Intentions");
  await setLevel(page, "activity", "Matching only");
  await openTab(page, "World");
  await tap(page, "Follow Milo");
  await expect(section(page)).toContainText("I’m on my way");

  // The notebook has the same settings, and a running search stops there too.
  await tap(page, "Notebook");
  await tap(page, "Save, then review who can see this");
  await setLevel(page, "availability", "Restricted");
  await tap(page, "Done");
  await expect(section(page)).toContainText("Search stopped");
  expect(await page.evaluate("worldEvents.state().stopped")).toBe(true);
});

test("a restricted meeting preference stays out of discovery updates", async ({ page }) => {
  await enterWorld(page);
  const facts = () => page.evaluate("JSON.stringify([currentFacts(), discoveryQuestions()])");
  expect(await facts()).toContain("You prefer one-on-one");
  await openTab(page, "Intentions");
  await setLevel(page, "meeting", "Restricted");
  expect(await facts()).not.toMatch(/[Yy]ou(r)? prefer|preference/);
  expect((await stored(page)).pace).toBe(0);
});

for (const [width, height] of [[320, 568], [390, 844], [1440, 900]]) {
  test(`every screen fits at ${width} px`, async ({ page, isMobile }) => {
    test.skip(isMobile === width > 640, "one project per size");
    await page.setViewportSize({ width, height });
    const shot = async (name: string) => {
      expect(await page.evaluate(() => {
        const open = document.querySelector("dialog[open]") ?? document.querySelector("#stage section")!;
        return Math.max(document.documentElement.scrollWidth - innerWidth, open.scrollWidth - open.clientWidth);
      }), name).toBeLessThanOrEqual(0);
      if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${width}-${name}.png`, fullPage: true, animations: "disabled" });
    };
    await review(page);
    await shot("1-review");
    await row(page, "meeting").getByRole("button").click();
    await shot("2-levels");
    await setLevelOpen(page, "Ask first");
    await shot("3-confirmed");
    await tap(page, "Keep these settings");
    await shot("4-ask");
    await describe(page, "chess");
    await shot("5-refused");
    await describe(page, "tennis");
    await shot("6-missing");
    await tap(page, "Saturday mornings");
    await shot("7-plan");
    await enter(page).click();
    await openTab(page, "Intentions");
    await shot("8-intentions");
    const last = page.getByRole("button", { name: "Go to the World" });
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
    const nav = (await page.getByRole("navigation", { name: "Primary" }).boundingBox())!;
    const box = (await last.boundingBox())!;
    expect(box.y + box.height).toBeLessThanOrEqual(nav.y);
    await openTab(page, "Chats");
    await shot("9-chats");
  });
}
const setLevelOpen = (page: Page, level: string) =>
  page.locator(".levels").getByRole("button", { name: new RegExp("^" + level) }).click();
