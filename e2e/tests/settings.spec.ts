import { test } from '@playwright/test'
import { chat, check, enter, expect, people, sent, uid } from '../support/relate'

test('every settings page says what is set now', async ({ page }) => {
  await enter(page, { blocks: [people.priya] })
  await page.goto('/settings')
  await expect(page.getByText('On. Other agents can find you.')).toBeVisible()
  await expect(page.getByText('1 person', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Reports/ })).toHaveCount(0)
  await check(page, 'settings')
  for (const section of ['profile', 'area', 'dating', 'data', 'devices']) {
    await page.goto(`/settings/${section}`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await check(page, `settings-${section}`)
  }
  await page.goto('/settings/nonsense')
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Nobody lives here')
})

test('changes save visibly, and a failed one says so', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/settings/discoverability')
  await page.getByRole('switch', { name: 'Other agents can find me' }).click()
  await expect(page.getByText('Saved. Other agents stopped looking at you.')).toBeVisible()
  await check(page, 'settings-discoverability')
  world.fail.add('PATCH /me')
  await page.getByRole('switch', { name: 'Other agents can find me' }).click()
  await expect(page.getByText('This was not saved')).toBeVisible()
  await expect(page.getByRole('switch', { name: 'Other agents can find me' })).not.toBeChecked()
  world.fail.clear()

  await page.goto('/settings/profile')
  await page.getByLabel(/One line about you/).fill('Learning to climb')
  await page.getByRole('button', { name: 'Save name and line' }).click()
  await expect(page.getByText('Saved. People see the change from now on.')).toBeVisible()
  await page.goto('/settings/area')
  await page.getByLabel(/Look for another city/).fill('Lisbon')
  await page.getByRole('radio', { name: /Lisbon/ }).click()
  await expect(page.getByText('Saved. Your time zone is Lisbon, Europe.')).toBeVisible()
})

test('dating says what stops before it is turned off', async ({ page }) => {
  await enter(page, { me: { dating_opt_in: true } })
  await page.goto('/settings/dating')
  await page.getByRole('button', { name: 'Stop romantic introductions' }).click()
  await expect(page.getByText('Your relationship searches pause immediately.')).toBeVisible()
  await check(page, 'settings-dating-off')
  await page.getByRole('dialog').getByRole('button', { name: 'Stop romantic introductions' }).click()
  await expect(page.getByText('Saved. Romantic introductions are off.')).toBeVisible()
})

test('notification choices, quiet hours and the message kind', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/settings/notifications')
  await expect(page.getByRole('switch', { name: 'New messages' })).toHaveAccessibleDescription('Someone wrote to you and you have not read it after 10 minutes.')
  await page.getByRole('switch', { name: 'Send me emails' }).click()
  await expect(page.getByRole('switch', { name: 'Hide private details in emails' })).toBeChecked()
  await page.getByRole('switch', { name: 'No emails at night' }).click()
  await expect(page.getByText('Saved. No emails from 22:00 until 08:00.')).toBeVisible()
  await page.getByRole('switch', { name: 'New messages' }).click()
  await expect.poll(() => world.preferences).toEqual({ email_enabled: true, email_mode: 'summary', muted_kinds: ['message'], quiet_start: '22:00', quiet_end: '08:00', hide_content: true })
  await check(page, 'settings-notifications')
})

test('unblock says what it does and does not do', async ({ page }) => {
  await enter(page, { blocks: [people.priya] })
  await page.goto('/settings/blocked')
  await check(page, 'settings-blocked')
  await page.getByRole('button', { name: 'Unblock Priya' }).click()
  await expect(page.getByText(/Your old chat stays closed/)).toBeVisible()
  await page.getByRole('dialog').getByRole('button', { name: 'Unblock Priya' }).click()
  await expect(page.getByRole('heading', { name: 'You have not blocked anyone' })).toBeVisible()
})

test('a deleted account can be unblocked using its list entry', async ({ page }) => {
  await enter(page, { blocks: [{ ...people.priya, first_name: 'A deleted account', deleted_account: true }] })
  await page.goto('/settings/blocked')
  await page.getByRole('button', { name: 'Unblock this person' }).click()
  const dialog = page.getByRole('dialog', { name: 'Unblock this person?' })
  await expect(dialog.getByText(/signs up again with the same email/)).toBeVisible()
  await dialog.getByRole('button', { name: 'Unblock this person' }).click()
  await expect(page.getByRole('heading', { name: 'You have not blocked anyone' })).toBeVisible()
})

test('deleting needs the typed word and ends on a public page', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/settings/delete')
  await expect(page.getByText('They disappear for that person too.')).toBeVisible()
  await check(page, 'settings-delete')
  await page.getByRole('button', { name: 'Delete my account' }).click()
  const confirm = page.getByRole('button', { name: 'Delete everything now' })
  await check(page, 'settings-delete-confirm')
  if (await confirm.isEnabled()) await confirm.click()
  expect(sent(world, 'DELETE', '/me')).toEqual([])
  await page.getByRole('dialog').getByRole('textbox').fill('DELETE')
  await confirm.click()
  await expect(page).toHaveURL(/\/account-deleted$/)
  expect(sent(world, 'DELETE', '/me')).toEqual([{ confirm: 'DELETE' }])
  await expect(page.getByRole('heading', { name: 'Your account is deleted' })).toBeVisible()
  await check(page, 'account-deleted')
})

test('billing: closed for sale, for sale, and Premium', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/billing')
  await expect(page.getByText('Premium cannot be bought here yet')).toBeVisible()
  await expect(page.getByRole('button', { name: /Get Premium/ })).toHaveCount(0)
  await check(page, 'billing-closed')
  world.billing.enabled = true
  await page.reload()
  await page.getByRole('button', { name: 'Get Premium for CAD 9.99 a month' }).click()
  await expect(page.getByText('You did not buy Premium')).toBeVisible()
  await check(page, 'billing')
  Object.assign(world.billing, { plan: 'premium', status: 'active', renews_at: '2027-01-20T00:00:00Z', cancels_at_period_end: true })
  await page.goto('/billing?checkout=success')
  await expect(page.getByText(/It is cancelled and ends on/)).toBeVisible()
  await check(page, 'billing-premium')
})

test('notifications centre', async ({ page }) => {
  const at = new Date().toISOString()
  const world = await enter(page, {
    chats: [chat(1)],
    notifications: [
      { id: uid(1), kind: 'message', title: 'Daniel wrote to you', body: '', link: `/chats/${uid(1)}`, read: false, created_at: at },
      { id: uid(2), kind: 'safety', title: 'A note about our guidelines', body: 'Please read them again.', link: '/notifications', read: false, created_at: at },
      { id: uid(3), kind: 'group', title: 'You are invited to a group', body: '', link: 'https://evil.example', read: true, created_at: '2026-01-05T10:00:00Z' },
    ],
  })
  await page.goto('/notifications')
  await expect(page.getByText('2 you have not opened yet.')).toBeVisible()
  await expect(page.locator('a[href*="evil"]')).toHaveCount(0)
  await check(page, 'notifications')
  await page.getByRole('link', { name: /Daniel wrote to you/ }).click()
  await expect(page).toHaveURL(new RegExp(`/chats/${uid(1)}`))
  expect(world.notifications[0]!.read).toBe(true)
  await page.goto('/notifications')
  await page.getByRole('button', { name: 'Mark all as read' }).click()
  await expect(page.getByText('Nothing new. You have seen everything.')).toBeVisible()
})

test('unsubscribe asks for one click and explains a broken link', async ({ page }) => {
  const world = await enter(page)
  await page.goto('/unsubscribe/good')
  await check(page, 'unsubscribe')
  expect(sent(world, 'POST', /unsubscribe/)).toEqual([])
  await page.getByRole('button', { name: 'Stop all notification emails' }).click()
  await expect(page.getByRole('heading', { name: 'Emails are off' })).toBeVisible()
  await page.goto('/unsubscribe/bad')
  await page.getByRole('button', { name: 'Stop all notification emails' }).click()
  await expect(page.getByRole('heading', { name: 'This link does not work' })).toBeVisible()
})

test('languages are shown by name even when a code is stored', async ({ page }) => {
  const world = await enter(page, { me: { languages: ['en', 'fr-CA'] } })
  await page.goto('/settings')
  await expect(page.getByRole('link', { name: /Area, languages and time zone/ })).toContainText('English, French')
  await page.goto('/settings/area')
  for (const name of ['English', 'French']) await expect(page.getByRole('checkbox', { name, exact: true })).toBeChecked()
  await expect(page.getByRole('checkbox', { name: 'en', exact: true })).toHaveCount(0)
  await page.getByRole('checkbox', { name: 'Spanish', exact: true }).click()
  await expect(page.getByText('Saved: English, French, Spanish.')).toBeVisible()
  expect(sent(world, 'PATCH', '/me')).toEqual([{ languages: ['English', 'French', 'Spanish'] }])
})
