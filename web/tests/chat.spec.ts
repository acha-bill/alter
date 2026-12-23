import { expect, test, type Page } from "@playwright/test";
import { enterWorld, guard } from "./journey";

const tab = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Primary" }).getByRole("button", { name, exact: true }).click();
const choice = (page: Page, name: string) =>
  page.locator("#agent-chat-choices").getByRole("button", { name, exact: true });
const newest = (page: Page) => page.getByRole("log").locator("p").last();

async function send(page: Page, text: string) {
  await page.getByLabel("Message to Milo").fill(text);
  await page.getByRole("button", { name: "Send", exact: true }).click();
}

test("tennis prompt collects availability and handles an unknown answer", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await tab(page, "Agent");
  await expect(page.getByText(/replies are scripted\. Nobody is contacted/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Agent", exact: true })).toBeFocused();
  await expect(page.locator("select")).toHaveCount(0);

  await send(page, "I want to learn tennis");
  await expect(newest(page)).toContainText("which of these times are you free?");
  for (const name of ["Saturday mornings", "Weekday evenings", "Sunday afternoons", "I’m not sure yet"]) {
    await expect(choice(page, name)).toBeVisible();
  }

  await send(page, "when the moon is full");
  await expect(newest(page)).toContainText("I didn’t understand that");
  await expect(newest(page)).toContainText("haven’t recorded anything");
  await expect(choice(page, "Weekday evenings")).toBeVisible();

  await choice(page, "I’m not sure yet").click();
  await expect(newest(page)).toContainText("recorded your availability as unknown");
  await expect(newest(page)).toContainText("World plan hasn’t changed: play tennis, Saturday mornings");

  await send(page, "Actually, weekday evenings work");
  await expect(page.getByRole("log")).toContainText("Recorded. Activity: play tennis. Availability: Weekday evenings.");
  await choice(page, "Open the World").click();
  await expect(page.locator("#stage")).toContainText("The Arena. I’ll look for someone to play tennis with on weekday evenings.");

  await tab(page, "Agent");
  await expect(page.getByRole("log")).toContainText("when the moon is full");
  await expect(page.getByRole("log").locator("p")).toHaveCount(10);
  clean();
});

test("free text is recorded only when it clearly fits one time", async ({ page }) => {
  await enterWorld(page);
  await tab(page, "Agent");
  await send(page, "tennis please");
  for (const vague of ["not Saturday", "Saturday or Sunday", "Sunday morning", "Tuesdays", "weekday mornings", "Saturday at 5pm"]) {
    await send(page, vague);
    await expect(newest(page), vague).toContainText("I didn’t understand that");
  }
  for (const [text, recorded] of [
    ["Any weekend", "Saturday mornings"],
    ["evenings are best", "Weekday evenings"],
    ["Sunday", "Sunday afternoons"],
  ]) {
    await send(page, text);
    await expect(page.getByRole("log").locator("p").nth(-2), text).toContainText(`Availability: ${recorded}.`);
  }
});

test("off-topic messages are answered honestly and user text stays text", async ({ page }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await tab(page, "Agent");
  const text = "<img src=x onerror=alert(1)> what’s the weather & news?";
  await send(page, text);
  await expect(page.getByRole("log").locator(".mine")).toContainText(text);
  await expect(page.getByRole("log").locator("img")).toHaveCount(0);
  await expect(newest(page)).toContainText("beginner tennis, meeting over coffee, or sketching outdoors");

  await send(page, "coffee then");
  await choice(page, "Sunday afternoons").click();
  await choice(page, "Open the World").click();
  await expect(page.locator("#stage")).toContainText("The Café. I’ll look for someone to meet for coffee with on Sunday afternoons.");
  clean();
});

test("changing the plan after a trip starts a new trip from Home", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await enterWorld(page);
  await page.getByRole("button", { name: /^Follow Milo/ }).click();
  await tab(page, "Agent");
  await choice(page, "I want to learn tennis").click();
  await choice(page, "Saturday mornings").click();
  await expect(newest(page)).toContainText("nothing changed");
  await choice(page, "Ask for something else").click();
  await choice(page, "I want to go sketching").click();
  await choice(page, "Sunday afternoons").click();
  await choice(page, "Open the World").click();
  await expect(page.locator("#stage")).toContainText("follow me to The Studio");
});

for (const [width, height] of [[320, 568], [390, 844], [1440, 900]]) {
  test(`the message box stays clear of the navigation at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await enterWorld(page);
    await tab(page, "Agent");
    const shot = async (name: string) => {
      if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/${width}-${name}.png`, animations: "disabled" });
    };
    await shot("open");
    await send(page, "I want to learn tennis");
    await expect(newest(page)).toBeInViewport({ ratio: 0.95 });
    await shot("question");
    await choice(page, "I’m not sure yet").click();
    await shot("unknown");
    await choice(page, "Saturday mornings").click();
    await shot("recorded");
    await page.getByLabel("Message to Milo").scrollIntoViewIfNeeded();
    await expect.poll(async () => {
      const box = (await page.locator("#agent-chat-form").boundingBox())!;
      const nav = (await page.getByRole("navigation", { name: "Primary" }).boundingBox())!;
      return nav.y - box.y - box.height;
    }).toBeGreaterThanOrEqual(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
