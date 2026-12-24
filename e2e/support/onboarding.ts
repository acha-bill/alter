import { expect, type Page } from '@playwright/test'

/** Carry the current intention through both setup screens without customising it. */
export async function keepApproach(page: Page) {
  await expect(page.getByRole('heading', { level: 1, name: 'Who would be a good match?' })).toBeVisible()
  await page.getByRole('button', { name: 'Choose a personality', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'How should I approach them?' })).toBeVisible()
  await page.getByRole('button', { name: 'Meet my agent', exact: true }).click()
}

export async function reviewPlan(page: Page, name = 'Pip') {
  await expect(page.getByRole('heading', { level: 1, name: 'Meet your agent' })).toBeVisible()
  await page.getByRole('button', { name: 'Keep this look' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'What will you call it?' })).toBeVisible()
  const field = page.getByLabel('Your agent’s name')
  await expect(field).toHaveValue('Pip')
  if (name !== 'Pip') await field.fill(name)
  await page.getByRole('button', { name: 'Review my plan' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Here’s my plan' })).toBeVisible()
}
