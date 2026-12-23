import { expect, test, type Page } from "@playwright/test";
import { enterWorld, guard, tap } from "./journey";

const districts = ["Home", "The Plaza", "The Café", "The Arena", "The District", "The Garden",
  "The Library", "The Harbour", "The Pavilion", "The Studio"];

type Box = { x: number; y: number; width: number; height: number };
const middle = (box: Box) => [box.x + box.width / 2, box.y + box.height / 2] as const;

/** Drags open map from one point to another with real pointer input. */
async function drag(page: Page, from: readonly [number, number], dx: number, dy: number) {
  await page.mouse.move(...from);
  await page.mouse.down();
  await page.mouse.move(from[0] + dx / 2, from[1] + dy / 2);
  await page.mouse.move(from[0] + dx, from[1] + dy);
  await page.mouse.up();
}

test("PixiJS draws the island and every district is reachable by dragging", async ({ page, isMobile }) => {
  const clean = await guard(page);
  await enterWorld(page);
  await expect(page.locator("#terrain canvas")).toBeAttached();
  const size = page.viewportSize()!;
  const start = [size.width * 0.3, size.height * 0.4] as const;

  for (const [index, name] of districts.entries()) {
    const pin = page.locator("#terrain").getByRole("button", { name, exact: true });
    // Drag until the landmark sits in the open part of the map, as a person would.
    for (let step = 0; step < 14; step++) {
      const [x, y] = middle((await pin.boundingBox())!);
      const dx = size.width / 2 - x, dy = size.height * 0.36 - y;
      if (Math.abs(dx) < size.width * 0.2 && Math.abs(dy) < size.height * 0.08) break;
      await drag(page, start, Math.max(-110, Math.min(110, dx)), Math.max(-110, Math.min(110, dy)));
    }
    if (isMobile) await pin.tap();
    else await pin.click();
    await expect(page.getByText(`District · ${index + 1} / 10`), name).toBeVisible();
    await expect(page.getByRole("heading", { name, exact: true })).toBeVisible();

    // The panel slides into place, so wait for it to settle clear of the navigation.
    await expect.poll(async () => {
      const panel = (await page.locator("#stage section").boundingBox())!;
      const nav = (await page.getByRole("navigation", { name: "Primary" }).boundingBox())!;
      return nav.y - panel.y - panel.height;
    }).toBeGreaterThanOrEqual(0);
    await tap(page, "Back to Milo");
  }
  clean();
});

test("two fingers zoom the map and the agent can be found again", async ({ page, isMobile }) => {
  test.skip(!isMobile, "touch only");
  await enterWorld(page);
  const scale = () => page.locator("#terrain").evaluate(el => new DOMMatrix(getComputedStyle(el).transform).a);
  const before = await scale();
  const cdp = await page.context().newCDPSession(page);
  const touch = (type: "touchStart" | "touchMove" | "touchEnd", gap?: number) =>
    cdp.send("Input.dispatchTouchEvent", {
      type, touchPoints: gap === undefined ? [] : [{ x: 190 - gap, y: 330, id: 0 }, { x: 190 + gap, y: 330, id: 1 }],
    });
  await touch("touchStart", 30);
  for (const gap of [40, 50, 60]) await touch("touchMove", gap);
  await touch("touchEnd");
  expect(await scale()).toBeGreaterThan(before * 1.3);

  await drag(page, [120, 330], 150, 60);
  await tap(page, "Find my agent");
  const [x] = middle((await page.locator("#traveler").boundingBox())!);
  expect(Math.abs(x - page.viewportSize()!.width / 2)).toBeLessThan(5);
});

test("the companion preview plays all twelve loops from the packed atlas", async ({ page }) => {
  const clean = await guard(page);
  await page.goto("/preview.html");
  await expect(page.getByRole("button", { name: "Pause motion" })).toBeEnabled();
  const atlas = await (await page.request.get("/sprites/atlas.json")).json();
  expect(Object.keys(atlas.animations)).toHaveLength(12);
  for (const frames of Object.values<string[]>(atlas.animations)) expect(frames).toHaveLength(8);
  // Equal untrimmed cells keep the foot anchor fixed, so frames cannot jitter.
  for (const { frame, trimmed } of Object.values<{ frame: { w: number; h: number }; trimmed: boolean }>(atlas.frames)) {
    expect([frame.w, frame.h, trimmed]).toEqual([160, 160, false]);
  }
  clean();
});
