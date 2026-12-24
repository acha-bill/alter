import type { Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { expect, test } from '../support/fixtures'
import { expectAppMail } from '../support/mail'
import { apiFor, enter, expectNoSidewaysScroll, shot } from '../support/me'
import { reviewPlan, showQuestions } from '../support/onboarding'

test.use({ trace: 'off', screenshot: 'off' })

const heading = (page: Page, name: string | RegExp) => expect(page.getByRole('heading', { level: 1, name })).toBeVisible()
const tap = (page: Page, name: string | RegExp) => page.getByRole('button', { name }).first().click()

async function check(page: Page, name: string) {
  await expectAccessible(page)
  await expectNoSidewaysScroll(page)
  await shot(page, name)
  await shot(page, `${name}-full`, true)
}

async function giveName(page: Page, name = 'Sam') {
  await page.getByLabel('First name').fill(name)
  await expect(page.getByLabel('Birth date')).toHaveCount(0)
  await tap(page, 'Continue')
}

test('from a new account to the first search', async ({ page }) => {
  test.setTimeout(150_000)
  const member = await enter(page)

  await heading(page, 'What should I call you?')
  await expect(page.getByText(/Hi, I’m Pip/)).toBeVisible()
  await expect(page.getByLabel('Tell me in your own words')).toHaveCount(0)
  await check(page, '01-welcome')
  await tap(page, 'Continue')
  await expect(page.getByText('Write your first name.')).toBeVisible()
  await check(page, '02-you')
  await expect(page.getByText(/Suggest my city|time zone|languages/i)).toHaveCount(0)
  await page.getByLabel(/City, province or country/).fill('Mississauga')
  await tap(page, 'Mississauga, Ontario, Canada')
  const patch = page.waitForResponse(response => response.request().method() === 'PATCH' && response.url().endsWith('/v1/me'))
  await giveName(page)
  const profile = await (await patch).json()
  expect(profile.area_label).toBe('Mississauga, Ontario, Canada')
  expect(profile).not.toHaveProperty('location')
  await heading(page, 'Tell me about yourself')
  await check(page, '03-about')
  const headline = 'I like small dinners and long walks.'
  await page.getByLabel('About me').fill(headline)
  await page.getByRole('checkbox', { name: 'Music', exact: true }).check()
  await page.getByRole('checkbox', { name: 'Cooking' }).check()
  await page.getByLabel(/Something else you enjoy/).fill('Chess')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('checkbox', { name: 'Chess' })).toBeChecked()
  await page.getByRole('checkbox', { name: 'Saturday mornings' }).check()
  await tap(page, 'Add a photo (optional)')
  await page.locator('input[type=file]').setInputFiles({ name: 'photo.png', mimeType: 'image/png', buffer: Buffer.from('not a picture') })
  await expect(page.getByText('We could not open that picture')).toBeVisible()
  await page.locator('input[type=file]').setInputFiles({ name: 'photo.png', mimeType: 'image/png', buffer: await page.getByRole('heading', { level: 1 }).screenshot() })
  await expect(page.getByAltText('Your photo')).toBeVisible()
  await page.reload()
  await expect(page.getByRole('checkbox', { name: 'Chess' })).toBeChecked()
  await expect(page.getByLabel('About me')).toHaveValue(headline)
  await tap(page, 'Continue')
  await heading(page, 'What’s your goal?')
  await expect(page.getByRole('button', { name: 'Dating' })).toBeVisible()
  await check(page, '04-intent')
  await expect(page.getByRole('button', { name: 'Show matching questions' })).toBeInViewport({ ratio: 1 })
  await showQuestions(page, { text: 'Find a relaxed badminton partner at weekends' })
  await expect(page.getByRole('button', { name: 'What pace of play do you enjoy?' })).toBeVisible()
  await check(page, '05-criteria')
  await expect(page.getByRole('button', { name: 'What pace of play do you enjoy?' })).toBeInViewport({ ratio: 1 })
  await expect(page.getByRole('button', { name: 'Meet my agent' })).toBeInViewport({ ratio: 1 })
  await tap(page, 'Meet my agent')
  await heading(page, 'Meet your agent')
  await page.getByRole('radio', { name: 'Fold' }).check()
  await page.getByRole('radio', { name: 'Indigo print' }).check()
  // Nothing is offered that the pictures cannot show.
  await expect(page.getByText('Part of Premium')).toHaveCount(0)
  await check(page, '06-look')
  await page.reload()
  await expect(page.getByRole('radio', { name: 'Indigo print' })).toBeChecked()
  await tap(page, 'Keep this look')
  await heading(page, 'What will you call it?')
  await page.getByLabel('Your agent’s name').fill('   ')
  await tap(page, 'Review my plan')
  await expect(page.getByText('Give your agent a name first')).toBeVisible()
  await page.getByLabel('Your agent’s name').fill('Pip')
  // The agent still has a private chat voice, independent of matching.
  await expect(page.getByText(/I['’]m Pip, and I['’]m glad to help/).filter({ visible: true })).toBeVisible()
  await check(page, '07-name')
  await tap(page, 'Review my plan')

  await heading(page, 'Here’s my plan')
  await expect(page.getByRole('button', { name: 'Edit intent' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Edit personality' })).toHaveCount(0)
  await check(page, '18-plan')
  await expect(page.getByRole('definition')).toHaveCount(0)
  await tap(page, 'Change what I share')
  const interests = page.getByRole('group', { name: 'Who may hear this: Interests' })
  await expect(interests.getByRole('radio', { name: /Shareable/ })).toBeChecked()
  await tap(page, 'Keep these settings')
  await tap(page, 'Change the plan')
  await page.getByRole('region', { name: 'A question from your agent' }).getByRole('button', { name: 'Beginner' }).click()
  await expect(page.getByText(/at beginner level/)).toBeVisible()
  await page.reload()
  await expect(page.getByText(/at beginner level/)).toBeVisible()
  await tap(page, 'Send Pip out')
  await heading(page, 'Pip is out in the World')
  await page.waitForTimeout(3000)
  await check(page, '19-arrival')
  await tap(page, 'Enable notifications')
  await expect(page).toHaveURL(/\/world$/)
  await expectAppMail(page.request, member.email, 'welcome')
  await page.goto('/settings/profile')
  await expect(page.getByLabel('One line about you')).toHaveValue(headline)
  await page.goto('/settings/sharing')
  for (const name of ['Share my location', 'Share Music']) {
    const control = page.getByRole('switch', { name, exact: true })
    await expect(control).toBeChecked()
    await control.click()
    await expect(control).not.toBeChecked()
    // Optimistic toggles stay enabled while the PATCH is in flight.
    await expect(control).not.toHaveAttribute('aria-busy', 'true')
    await expect(control).toBeEnabled()
  }
  await page.reload()
  await expect(page.getByRole('switch', { name: 'Share my location' })).not.toBeChecked()
  await expect(page.getByRole('switch', { name: 'Share Music', exact: true })).not.toBeChecked()
  await expect(page.getByRole('switch', { name: 'Share Cooking' })).toBeChecked()
})

test('skipping everything still leads to an agent', async ({ page }) => {
  test.setTimeout(90_000)
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.setViewportSize({ width: 320, height: 640 })
  // A declined permission must still open the World and keep email fallback.
  await page.addInitScript(() => {
    Object.defineProperty(window, 'PushManager', { value: class {} })
    Object.defineProperty(window, 'Notification', { value: {
      permission: 'default',
      requestPermission: async () => {
        sessionStorage.setItem('permission-requests', String(Number(sessionStorage.getItem('permission-requests')) + 1))
        return 'denied'
      },
    } })
    Object.defineProperty(navigator, 'serviceWorker', { value: {
      register: async () => undefined,
      getRegistration: async () => ({ active: true, getNotifications: async () => [], pushManager: { getSubscription: async () => null } }),
    } })
  })
  await page.route('**/v1/notifications/push', route => route.fulfill({ json: { enabled: true, public_key: 'AQID' } }))
  const member = await enter(page)
  await giveName(page, 'Ada')
  await expectNoSidewaysScroll(page)
  await heading(page, 'Tell me about yourself')
  // A stale link to the old result screen must never reopen the generic quiz.
  await page.goto('/onboarding?at=result')
  await heading(page, 'Tell me about yourself')
  await tap(page, 'Continue')
  await heading(page, 'What’s your goal?')
  await tap(page, 'Decide later')
  await heading(page, 'Meet your agent')
  await check(page, '20-look-small')
  // The address cannot be used to run ahead.
  await page.goto('/onboarding?at=privacy')
  await heading(page, 'Meet your agent')
  await tap(page, 'Keep this look')
  await tap(page, 'Review my agent')
  await heading(page, 'Your agent is ready')
  await check(page, '21-skip-small')
  await tap(page, 'Finish without a search')
  await heading(page, 'Pip is ready')
  await expect(page.getByRole('button', { name: /maybe later|not now|email/i })).toHaveCount(0)
  await expect(page.getByText(/If we can’t reach any of your devices/)).toBeVisible()
  expect(await page.evaluate(() => sessionStorage.getItem('permission-requests'))).toBeNull()
  await tap(page, 'Enable notifications')
  await expect(page).toHaveURL(/\/world$/)
  const api = await apiFor(page)
  expect(await page.evaluate(() => sessionStorage.getItem('permission-requests'))).toBe('1')
  expect(await api('GET', '/v1/notifications/preferences')).toMatchObject({ email_enabled: true, email_mode: 'immediate', hide_content: true })
  expect((await api('GET', '/v1/intentions')).items).toEqual([])
  const reminder = 'Private test reminder'
  await api('POST', '/v1/reminders', { body: reminder, due_at: new Date(Date.now() + 3000).toISOString() })
  await expectAppMail(page.request, member.email, 'welcome')
  await expectAppMail(page.request, member.email, 'notification', reminder)
  await page.goto('/notifications')
  await expect(page.getByRole('heading', { level: 1, name: 'Notifications' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Enable notifications' })).toHaveCount(0)
})

test('a failed save keeps what was typed and can be repeated', async ({ page }) => {
  await enter(page)
  await page.route('**/v1/me/eligibility', (route) => route.abort())
  await giveName(page, 'Noor')
  await expect(page.getByText('We could not reach Say Hi For Me')).toBeVisible()
  await expect(page.getByLabel('First name')).toHaveValue('Noor')
  await page.unroute('**/v1/me/eligibility')
  await tap(page, 'Continue')
  await heading(page, 'Tell me about yourself')
})

test('Pip turns one intent into a plan without a quiz or early activation', async ({ page }) => {
  test.setTimeout(90_000)
  let starts = 0
  let quizRequests = 0
  page.on('request', request => {
    if (request.method() === 'POST' && /\/intentions\/[^/]+\/activate$/.test(request.url())) starts++
    if (request.url().endsWith('/v1/personality/next')) quizRequests++
  })
  await enter(page)
  await giveName(page, 'Ari')
  await heading(page, 'Tell me about yourself')
  await check(page, 'first-preview')
  await page.reload()
  await tap(page, 'Continue')
  await showQuestions(page, { example: 'Mentors' })
  await tap(page, 'Meet my agent')
  await reviewPlan(page)
  await expect(page.getByText(/I’ll look for .*mentor/i)).toBeVisible()
  await tap(page, 'Look online instead')
  await expect(page.getByText(/who can meet online/)).toBeVisible()
  await expect(page.getByRole('definition')).toHaveCount(0)
  await shot(page, 'first-plan')
  expect(starts).toBe(0)
  await tap(page, 'Send Pip out')
  await heading(page, 'Pip is out in the World')
  expect(starts).toBe(1)
  expect(quizRequests).toBe(0)
})

test('a province is enough to finish setup and a local search still asks for a city', async ({ page, context }) => {
  test.setTimeout(90_000)
  await context.clearPermissions()
  await page.setViewportSize({ width: 320, height: 640 })
  await enter(page)
  await page.getByLabel(/City, province or country/).fill('Ontario')
  await page.getByRole('button', { name: 'Ontario, Canada', exact: true }).click()
  await giveName(page, 'Mika')
  await heading(page, 'Tell me about yourself')
  await tap(page, 'Continue')
  await showQuestions(page, { example: 'Friends' })
  await tap(page, 'Meet my agent')
  await reviewPlan(page)
  await expect(page.getByRole('button', { name: 'Send Pip out' })).toHaveCount(0)
  await tap(page, 'Choose my city')
  await tap(page, 'Remove this place')
  await page.getByLabel(/City, province or country/).fill('Toronto')
  await page.getByRole('button', { name: 'Toronto, Ontario, Canada', exact: true }).click()
  await tap(page, 'Save and continue')
  await heading(page, 'Here’s my plan')
  await expect(page.getByRole('button', { name: 'Send Pip out' })).toBeVisible()
  await expectNoSidewaysScroll(page)
})

test('legacy quiz and tone links keep the current intent and its saved choices', async ({ page }) => {
  await enter(page)
  await giveName(page)
  await heading(page, 'Tell me about yourself')
  await tap(page, 'Continue')
  await showQuestions(page, { example: 'Dating' })
  const relationship = 'What kind of relationship are you looking for?'
  await tap(page, relationship)
  await page.getByRole('button', { name: 'Long-term', exact: true }).click()
  await page.getByRole('checkbox', { name: 'Any answer is fine', exact: true }).check()
  await tap(page, 'Done with this question')
  for (const old of ['check', 'voice']) {
    await page.goto('/onboarding?at=' + old)
    await heading(page, 'What matters in a match?')
    await expect(page.getByText('Your answer · Long-term')).toBeVisible()
    await expect(page.getByText(/Any answer is fine/i)).toBeVisible()
  }
  await tap(page, 'Back')
  await heading(page, 'Tell me about yourself')
  await tap(page, 'Continue')
  await heading(page, 'What matters in a match?')
  await expect(page.getByText('Your answer · Long-term')).toBeVisible()
})

test('the animated guide stays in the scene at phone and desktop widths', async ({ page }, info) => {
  await enter(page)
  const figure = page.getByRole('img', { name: 'Pip, your guide' })
  await expect(figure).toBeVisible()
  const greeting = page.getByText(/Hi, I’m Pip/)
  for (const width of info.project.name === 'phone' ? [320, 390] : [768, 1440]) {
    await page.setViewportSize({ width, height: 740 })
    await expect.poll(async () => {
      const [sprite, bubble, main] = await Promise.all([figure.boundingBox(), greeting.boundingBox(), page.getByRole('main').boundingBox()])
      if (!sprite || !bubble || !main) return false
      const right = sprite.x + sprite.width
      const bottom = sprite.y + sprite.height
      return sprite.x >= 0 && sprite.y >= 0 && right <= width && bottom <= 740 &&
        (width < 1024 ? bottom <= main.y && right <= bubble.x : right <= main.x && sprite.y >= bubble.y + bubble.height)
    }).toBe(true)
    await expectNoSidewaysScroll(page)
  }
})
