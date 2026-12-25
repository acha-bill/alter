import { expect, type Page } from '@playwright/test'

type Goal = { example: string } | { text: string }

const title = (page: Page, name: string | RegExp) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible()

export const compatibilityIntro = (page: Page) => page.getByRole('main').getByText(/goes both ways/)

const listTitle = 'What makes a good match?'

/** From the second screen to the introduction of compatibility. One sentence is all that is asked. */
export async function describeGoal(page: Page, goal: Goal) {
  await title(page, 'Who would you like to meet?')
  await expect(page.getByText('Who to meet · Step 2 of 4')).toBeVisible()
  const input = page.getByLabel('Tell me in your own words')
  if ('text' in goal) await input.fill(goal.text)
  else await page.getByRole('button', { name: goal.example, exact: true }).click()
  await expect(input).not.toHaveValue('')
  await page.getByRole('button', { name: 'Next: compatibility', exact: true }).click()
  await expect(page.getByText('Compatibility · Step 3 of 4')).toBeVisible()
  await title(page, listTitle)
}

/** On to the plan from the list of questions, with or without any. */
export async function skipCompatibility(page: Page) {
  await title(page, listTitle)
  await page.getByRole('button', { name: /^(Skip and see|See) my plan$/ }).click()
  await title(page, 'Here’s my plan')
}

/** Opens a question from the list. Its row also shows the answers, so only the start of the name is given. */
export const question = (page: Page, text: string) => page.getByRole('button', { name: new RegExp('^' + text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')) })

/** One of the optional rows under the plan. */
export const row = (page: Page, name: 'Change the plan' | 'Tap what’s true about you' | 'Choose what I may share' | RegExp) =>
  page.getByRole('region', { name: /Make it yours/ }).getByRole('button', { name })

/** From the plan back to the questions the agent will check. */
export async function openChecks(page: Page) {
  await row(page, /^Compatibility/).click()
  await title(page, listTitle)
  await expect(compatibilityIntro(page)).toBeVisible()
}

export async function renameAgent(page: Page, name: string) {
  await row(page, /^Change .* name or look/).click()
  await title(page, 'Make your agent yours')
  await page.getByLabel('Your agent’s name').fill(name)
  await page.getByRole('button', { name: 'Save and see the plan' }).click()
  await title(page, 'Here’s my plan')
}
