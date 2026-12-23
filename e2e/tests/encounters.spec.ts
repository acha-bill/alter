import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { signUp } from '../support/member'

test.use({ trace: 'off', screenshot: 'off' })

test('A walk opens the current chat, updates in place and stays in Discoveries', async ({ page }, info) => {
  if (info.project.name === 'phone') await page.setViewportSize({ width: 320, height: 640 })
  const agent = { id: 'walk-test', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none', autonomy: 'balanced' }
  const partner = { ...agent, name: 'Sol', test_member: true }
  const guest = { ...agent, name: 'Pip', test_member: true }
  const date = new Date().toISOString()
  let count = 1
  let choice = ''
  const exchange = [
    { from: 'mine', speaker: agent.name, body: 'Outside or by the window?' },
    { from: 'theirs', speaker: partner.name, body: 'Outside for me.' },
    { from: 'theirs', speaker: guest.name, body: 'Room for one more?' },
  ].map(line => ({ ...line, kind: 'statement', certainty: 'unknown', created_at: date }))
  let controls = { spontaneous_enabled: true, social_mode: 'balanced', serendipity_enabled: true, frequency: 'weekly', max_distance_km: 25, excluded_categories: [], excluded_topics: [], serendipity_categories: [] }
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', discoverable: true, plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/agent', route => route.fulfill({ json: agent }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0, totals: { exploring_now: null },
    activity: { state: 'investigating', encounter_id: 'walk', phase: count === 1 ? 'greeting' : 'talking', partner,
      district: 'cafe', companions: count > 2 ? [partner, guest] : [partner], speaker: count - 1, line: exchange[count - 1]!.body, text: 'Fern stopped to chat.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  await page.route('**/v1/world/conversations', route => route.fulfill({ json: { items: [{
    id: 'walk', partner, participants: count > 2 ? [partner, guest] : [partner], district: 'cafe',
    previous_district: 'pier', meetings: 2, spontaneous: true, updated_at: date, checks: [],
    status: 'talking', exchange: exchange.slice(0, count),
  }, {
    id: 'check', partner, participants: [partner], district: 'bakery', updated_at: date, checks: [],
    previous_district: 'pier', meetings: 2, spontaneous: true,
    status: choice === 'investigate' ? 'ready' : 'closed', discovery_id: choice === 'investigate' ? 'introduction' : undefined,
    exchange: exchange.slice(0, 2), owner_question: 'Should I look into a coffee meetup?', owner_answer: choice || undefined,
  }] } }))
  await page.route('**/v1/world/conversations/check/decision', route => {
    expect(route.request().method()).toBe('POST')
    choice = route.request().postDataJSON().decision
    return route.fulfill({ status: 204 })
  })
  await page.route('**/v1/discovery-controls', route => {
    if (route.request().method() === 'PUT') controls = route.request().postDataJSON()
    return route.fulfill({ json: controls })
  })
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const read = page.getByRole('button', { name: 'Read chat', exact: true })
  await expect(read).toBeInViewport()
  const bubble = page.locator('[data-speaking=true]')
  await expect(bubble).toHaveAttribute('data-state', 'shown')
  await expect(bubble).toBeInViewport({ ratio: 1 })
  count = 2
  await expect(bubble).toHaveAccessibleName(/Sol .*Test member.* says/)
  await bubble.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText(exchange[1]!.body, { exact: true })).toBeVisible()
  await expect(dialog.getByText('Waiting for a reply')).toBeVisible()
  count = 3
  await expect(dialog.getByText(exchange[2]!.body, { exact: true })).toBeVisible()
  await expect(dialog.getByRole('button', { name: /Waiting for you/ })).toHaveAttribute('aria-expanded', 'false')
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: /Discoveries/ }).click()
  await page.getByRole('link', { name: /Agent chats.*question for you/ }).click()
  await expect(page).toHaveURL(/discoveries\?view=chats&chat=check$/)
  await expect(page.getByRole('button', { name: /Sol.*Pip/ })).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByRole('region', { name: 'Private question' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'View introduction' })).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1)
  await page.getByRole('button', { name: 'Look into this' }).click()
  await expect.poll(() => choice).toBe('investigate')
  await expect(page.getByText(/You asked Fern to look into an introduction/)).toBeVisible()
  await expect(page.getByText(/have met twice/)).toBeVisible()
  await expect(page.getByRole('link', { name: 'View introduction' })).toHaveAttribute('href', '/discoveries/introduction')
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1)
  await page.getByRole('link', { name: 'Social behaviour' }).click()
  await page.getByRole('switch', { name: 'Chat while wandering' }).click()
  await expect.poll(() => controls.spontaneous_enabled).toBe(false)
  expect(controls.serendipity_enabled).toBe(true)
})
