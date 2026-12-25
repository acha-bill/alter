import { expect, type Page } from '@playwright/test'

/** On a phone the status card starts as a small floating button. */
export async function openCard(page: Page) {
  const head = page.getByRole('region', { name: /^What .* is doing$/ }).locator('button[aria-expanded]')
  if (await head.getAttribute('aria-expanded') === 'false') await head.click()
  await expect(head).toHaveAttribute('aria-expanded', 'true')
}
