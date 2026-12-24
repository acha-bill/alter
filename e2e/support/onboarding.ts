import { expect, type Page } from '@playwright/test'

export function compatibilityIntro(page: Page) {
  return page.getByRole('main').getByText('Compatibility goes both ways. Your agent checks whether their answers fit what you want and yours fit what they want.', { exact: true })
}

export async function showQuestions(page: Page, goal: { example: string } | { text: string }) {
  const heading = page.getByRole('heading', { level: 1 })
  await expect(heading).toHaveText('What’s your goal?')
  await expect(heading).toBeVisible()
  await expect(page.getByText(/Step\s+2\s+of\s+4/)).toBeVisible()
  const input = page.getByLabel('Tell me in your own words')
  if ('text' in goal) await input.fill(goal.text)
  else await page.getByRole('button', { name: goal.example, exact: true }).click()
  await expect(input).not.toHaveValue('')
  await page.getByRole('button', { name: 'Show matching questions', exact: true }).click()
  await expect(page.getByRole('button', { name: 'Change goal', exact: true })).toBeVisible()
  await expect(heading).toHaveText('What matters in a match?')
  await expect(compatibilityIntro(page)).toBeVisible()
  await expect(heading).toBeVisible()
  await expect(page.getByText(/Step\s+2\s+of\s+4/)).toBeVisible()
  await expect(page.getByRole('heading', { name: 'What matters to you?' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Choose a personality' })).toHaveCount(0)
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
