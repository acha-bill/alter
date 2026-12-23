import { expect, test } from "@playwright/test";

test("the Alter landing page fits the viewport", async ({ page }) => {
  const response = await page.goto("/");
  expect(response?.status()).toBe(200);
  await expect(page).toHaveTitle("Alter");

  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: /Your world is/i }))
    .toBeInViewport({ ratio: 1 });
  await expect(main.getByRole("button", { name: "Start personality check" })).toBeInViewport({ ratio: 1 });

  const overflow = await page.evaluate(() => {
    const root = document.documentElement;
    return root.scrollWidth - root.clientWidth;
  });
  expect(overflow).toBeLessThanOrEqual(0);
});
