import type { Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { register, signUp } from '../support/member'

/** Presents a new member as one who has finished onboarding, with some unread items. */
async function finishOnboarding(page: Page) {
  await page.route('**/v1/me', (route) =>
    route.fulfill({ json: { email: 'e2e@alter.test', first_name: 'Sam', languages: ['English'], timezone: 'America/Toronto', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 2, chats: 1, notifications: 12, approvals: 0 } } }),
  )
}

test('five destinations, unread counts and sign out', async ({ page }) => {
  await finishOnboarding(page)
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  await expect(page).toHaveURL(/\/world$/)
  const main = page.getByRole('navigation', { name: 'Main' }).filter({ visible: true })
  await expect(main.getByRole('link')).toHaveText([/World/, /Agent/, /Discoveries/, /Chats/, /Goals/])
  await expect(main.getByRole('link', { name: 'Discoveries 2 new' })).toBeVisible()
  for (const [name, path] of [['Goals', 'intentions'], ['Agent', 'agent'], ['Discoveries', 'discoveries'], ['Chats', 'chats']] as const) {
    await main.getByRole('link', { name }).click()
    await expect(page).toHaveURL(new RegExp(`/${path}$`))
    await expect(main.getByRole('link', { name })).toHaveAttribute('aria-current', 'page')
  }
  await page.goBack()
  await expect(page).toHaveURL(/\/discoveries$/)
  await expectAccessible(page)
  await page.getByRole('navigation', { name: 'Account' }).filter({ visible: true }).getByRole('link', { name: 'Settings' }).click()
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/sign-in\?reason=signed-out$/)
  await expect(page.getByText('You are signed out on this device')).toBeVisible()
  await page.goto('/world')
  await expect(page).toHaveURL(/\/sign-in/)
})

test('onboarding cannot be skipped', async ({ page }) => {
  await register(page)
  await page.goto('/discoveries')
  await expect(page).toHaveURL(/\/onboarding$/)
})
