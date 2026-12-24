import { test } from '@playwright/test'
import { chat, check, enter, expect, people, sent, uid } from '../support/relate'

test('every settings page says what is set now', async ({ page }) => {
  await enter(page, { blocks: [people.priya] })
  await page.route('**/v1/memories', route => route.fulfill({ json: { items: [] } }))
  await page.route('**/v1/places', route => route.fulfill({ json: {} }))
  await page.goto('/settings')
  await expect(page.getByText('On. Other agents can find you.')).toBeVisible()
  await expect(page.getByText('1 person', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: /^Reports/ })).toHaveCount(0)
  await check(page, 'settings')
  for (const section of ['profile', 'area', 'sharing', 'data', 'devices']) {
    await page.goto(`/settings/${section}`)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    if (section === 'devices' && process.env.GOOGLE_ONLY === 'true') {
      await expect(page.getByRole('heading', { name: 'Sign in with Google' })).toBeVisible()
      await expect(page.locator('a[href="/reset-password"]')).toHaveCount(0)
    }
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
})

test('dating is available through intentions without a global switch', async ({ page }) => {
  await enter(page)
  await page.goto('/settings')
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await expect(page.locator('a[href="/settings/dating"]')).toHaveCount(0)
})

test('without email delivery, notification choices still work in Say Hi For Me', async ({ page }) => {
  const world = await enter(page)
  world.preferences.email_enabled = false
  await page.route('**/config.json', async route => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), auth_url: '', email_enabled: false, billing_enabled: false } })
  })
  await page.goto('/settings')
  const settings = page.locator('a[href="/settings/notifications"]')
  await expect(settings).toContainText('Device alerts')
  await settings.click()
  const messages = page.getByRole('switch', { name: 'New messages' })
  await expect(messages).toBeVisible()
  await expect(page.getByRole('switch', { name: /email|billing/i })).toHaveCount(0)
  await expect(page.getByRole('main')).toContainText('Email backup is unavailable')
  await messages.click()
  await expect.poll(() => world.preferences).toMatchObject({ email_enabled: false, muted_kinds: ['message'] })
  await page.goto('/notifications/reminders')
  await expect(page.getByText('How reminders arrive')).toBeVisible()
  await expect(page.getByRole('main')).not.toContainText(/email/i)
})

test('a member can register and remove this browser without sending an alert', async ({ page }) => {
  const world = await enter(page)
  await page.route('**/config.json', async route => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), auth_url: '' } })
  })
  await page.addInitScript(() => {
    // Use a local PushManager so a CI run never contacts a real push service.
    let subscribed = false
    const fixture = {
      endpoint: 'https://fcm.googleapis.com/fcm/send/test-device',
      toJSON: () => ({ keys: { p256dh: 'fixture-public', auth: 'fixture-auth' } }),
      unsubscribe: async () => { subscribed = false; return true },
    }
    Object.defineProperty(window, 'PushManager', { value: class {} })
    Object.defineProperty(window, 'Notification', { value: { permission: 'granted' } })
    Object.defineProperty(navigator, 'serviceWorker', { value: {
      register: async () => undefined,
      getRegistration: async () => ({
        active: true, getNotifications: async () => [],
        pushManager: {
          getSubscription: async () => subscribed ? fixture : null,
          subscribe: async () => { subscribed = true; return fixture },
        },
      }),
    } })
  })
  await page.route('**/v1/notifications/push', route => route.request().method() === 'GET'
    ? route.fulfill({ json: { enabled: true, public_key: 'AQID' } })
    : route.fallback())
  await page.goto('/settings/notifications')
  await page.getByRole('button', { name: 'Enable notifications' }).click()
  await expect(page.getByText('Notifications are on for this device.')).toBeVisible()
  await page.getByRole('button', { name: 'Turn off on this device' }).click()
  await expect(page.getByRole('button', { name: 'Enable notifications' })).toBeVisible()
  expect(world.calls.filter(c => c.path === '/notifications/push').map(c => c.method)).toEqual(['PUT', 'DELETE'])
})

test('notification choices, quiet hours and the message kind', async ({ page }) => {
  const world = await enter(page)
  await page.route('**/config.json', async route => {
    const response = await route.fetch()
    await route.fulfill({ response, json: { ...await response.json(), auth_url: '', email_enabled: true } })
  })
  await page.goto('/settings/notifications')
  await expect(page.getByRole('switch', { name: 'New messages' })).toHaveAccessibleDescription('Someone wrote to you and you have not read it after 10 minutes.')
  const backup = page.getByRole('switch', { name: 'Send me backup emails' })
  await expect(backup).toBeChecked()
  await backup.click()
  await expect.poll(() => world.preferences.email_enabled).toBe(false)
  await backup.click()
  await expect(page.getByRole('switch', { name: 'Hide private details in emails' })).toBeChecked()
  await page.getByRole('switch', { name: 'Pause alerts during quiet hours' }).click()
  await expect(page.getByText('Saved. Alerts pause from 22:00 until 08:00.')).toBeVisible()
  await page.getByRole('switch', { name: 'New messages' }).click()
  await expect.poll(() => world.preferences).toEqual({ email_enabled: true, email_mode: 'immediate', muted_kinds: ['message'], quiet_start: '22:00', quiet_end: '08:00', hide_content: true })
  await check(page, 'settings-notifications')
})

test('settings omit blocked people when there are no historical entries', async ({ page }) => {
  await enter(page)
  const loaded = page.waitForResponse('**/v1/blocks')
  await page.goto('/settings')
  await loaded
  await expect(page.getByRole('link', { name: /Blocked people/ })).toHaveCount(0)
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
  await expect(page.getByRole('heading', { name: 'You are on the Free plan' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'What you have used' })).toBeVisible()
  await expect(page.getByText(/Premium/i)).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Get Premium/ })).toHaveCount(0)
  await check(page, 'billing-closed')
  world.billing.enabled = true
  await page.reload()
  await expect(page.getByRole('row', { name: 'Introductions No limit No limit' })).toBeVisible()
  await expect(page.getByRole('row', { name: 'Looking while you’re away Ongoing Ongoing' })).toBeVisible()
  await expect(page.getByRole('row', { name: 'Chance conversations on the island No limit No limit' })).toBeVisible()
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

test('location is chosen by name with no language or time zone questions', async ({ page }) => {
  const world = await enter(page, { me: { area_label: '', languages: ['en', 'fr-CA'] } })
  const place = 'Victoria, British Columbia, Canada'
  await page.route('**/v1/places', route => route.fulfill({ json: { [place]: [48.428, -123.365] } }))
  await page.goto('/settings')
  await page.getByRole('link', { name: /^My location/ }).click()
  await expect(page.getByRole('main')).not.toContainText(/language|time zone|suggest my city/i)
  await page.getByRole('searchbox').fill('Vict')
  await page.getByRole('button', { name: place, exact: true }).click()
  await page.getByRole('button', { name: 'Save location' }).click()
  await expect(page.getByText('Location saved.')).toBeVisible()
  expect(sent(world, 'PATCH', '/me')).toEqual([{ area_label: place }])
})

test('sharing settings change one detail at a time and recover from errors', async ({ page }) => {
  await enter(page)
  const items = [
    { id: uid(10), category: 'identity', key: 'identity.area', body: 'Lives around Mississauga', visibility: 'shareable' },
    { id: uid(11), category: 'interests', key: 'interest.music', body: 'Enjoys music', visibility: 'shareable' },
    { id: uid(12), category: 'interests', key: 'interest.art', body: 'Enjoys art', visibility: 'ask' },
    { id: uid(13), category: 'availability', key: 'availability.sat', body: 'Free on Saturday mornings', visibility: 'matching' },
    { id: uid(14), category: 'personality', key: 'personality.summary', body: 'Enjoys small groups', visibility: 'private' },
  ].map(item => ({ ...item, source: 'onboarding' }))
  await page.route('**/v1/memories', route => route.fulfill({ json: { items } }))
  let fail = false
  await page.route('**/v1/memories/*', route => {
    if (fail) return route.fulfill({ status: 422, json: { error: { code: 'invalid', message: 'Please try again.' } } })
    const item = items.find(row => route.request().url().endsWith(row.id))!
    item.visibility = route.request().postDataJSON().visibility
    return route.fulfill({ json: item })
  })
  await page.goto('/settings')
  await page.getByRole('link', { name: /^What I share/ }).click()
  const place = page.getByRole('switch', { name: 'Share my location' })
  const music = page.getByRole('switch', { name: 'Share Music' })
  await expect(place).toBeChecked()
  await expect(music).toBeChecked()
  await expect(page.getByRole('switch', { name: 'Share Art' })).toHaveAccessibleDescription(/asks you each time/)
  await expect(page.getByRole('switch', { name: /Saturday mornings/ })).toHaveAccessibleDescription(/choose people/)
  await expect(page.getByRole('switch', { name: 'Share my description' })).toHaveAccessibleDescription(/between you and your agent/)
  await place.click()
  await expect.poll(() => items[0]!.visibility).toBe('restricted')
  await expect(music).toBeChecked()
  await page.reload()
  await expect(place).not.toBeChecked()
  fail = true
  await music.click()
  await expect(page.getByText('This was not saved')).toBeVisible()
  await expect(music).toBeChecked()
  fail = false
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect.poll(() => items[1]!.visibility).toBe('restricted')
  await place.click()
  await expect.poll(() => items[0]!.visibility).toBe('shareable')
  expect(items.slice(2).map(item => item.visibility)).toEqual(['ask', 'matching', 'private'])
})

test('sharing includes interests and details from Talk with their original permissions', async ({ page }) => {
  await enter(page)
  const items = [
    { id: uid(15), category: 'interests', body: 'Loves pottery', visibility: 'matching', source: 'chat' },
    { id: uid(16), category: 'background', body: 'Teacher', visibility: 'private', source: 'chat' },
  ]
  await page.route('**/v1/memories', route => route.fulfill({ json: { items } }))
  await page.route('**/v1/memories/*', route => {
    const change = route.request().postDataJSON()
    expect(change).toEqual({ body: 'Music teacher' })
    Object.assign(items[1]!, change)
    return route.fulfill({ json: items[1] })
  })
  await page.goto('/settings/sharing')
  await expect(page.getByRole('switch', { name: /Share pottery/i })).not.toBeChecked()
  await expect(page.getByRole('link', { name: 'Edit interests' })).toHaveAttribute('href', '/agent?tab=interests')
  await page.getByText('Edit or remove saved details').click()
  await page.getByRole('button', { name: /Teacher/ }).click()
  await page.getByRole('textbox', { name: 'Saved detail' }).fill('Music teacher')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByRole('button', { name: /Music teacher/ })).toBeVisible()
  expect(items[1]!.visibility).toBe('private')
})
