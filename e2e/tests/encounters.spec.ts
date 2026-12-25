import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { signUp } from '../support/member'
import { mockUpdates } from '../support/updates'
import { openCard } from '../support/world'

test.use({ trace: 'off', screenshot: 'off' })

test('Completed transcripts open in Agent updates while the map stays wordless', async ({ page }, info) => {
  if (info.project.name === 'phone') await page.setViewportSize({ width: 320, height: 640 })
  const agent = { id: 'walk-test', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none', autonomy: 'balanced' }
  const partner = { ...agent, name: 'Sol', test_member: true }
  const guest = { ...agent, name: 'Pip', test_member: true }
  const date = new Date().toISOString()
  let choice = ''
  const requested: string[] = []
  let revoked = false
  const stale = crypto.randomUUID()
  const exchange = [
    { from: 'mine', speaker: agent.name, body: 'Outside or by the window?' },
    { from: 'theirs', speaker: partner.name, body: 'Outside for me.' },
    { from: 'theirs', speaker: guest.name, body: 'Room for one more?' },
  ].map(line => ({ ...line, kind: 'statement', certainty: 'unknown', created_at: date }))
  const oldExchange = [{ ...exchange[0]!, body: stale }]
  let controls = { spontaneous_enabled: true, social_mode: 'balanced', serendipity_enabled: true, frequency: 'weekly', max_distance_km: 25, excluded_categories: [], excluded_topics: [], serendipity_categories: [] }
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', discoverable: true, plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/agent', route => route.fulfill({ json: agent }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0,
    activity: { state: 'investigating', encounter_id: 'walk', phase: 'talking', partner,
      district: 'cafe', companions: [partner, guest], speaker: 0, line: stale, text: 'Fern stopped to chat.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  await mockUpdates(page, () => [{
    id: 'check', partner, participants: [partner], district: 'bakery', updated_at: date, checks: [],
    previous_district: 'pier', meetings: 2, spontaneous: true,
    status: choice === 'investigate' ? 'ready' : 'closed', discovery_id: choice === 'investigate' ? 'introduction' : undefined,
    exchange: oldExchange, owner_question: 'Should I look into a coffee meetup?', owner_answer: choice || undefined,
  }, {
    id: 'past', partner, participants: [partner, guest], district: 'cafe',
    previous_district: 'pier', meetings: 2, spontaneous: true, updated_at: date, checks: [],
    status: 'closed', exchange: oldExchange,
  }, {
    id: 'walk', partner, district: 'cafe', spontaneous: true, updated_at: date, checks: [],
    status: 'talking', exchange: oldExchange,
  }])
  await page.route('**/v1/world/conversations/*/transcript', route => {
    const id = new URL(route.request().url()).pathname.split('/').at(-2)!
    requested.push(id)
    expect(route.request().method()).toBe('GET')
    if (revoked) return route.fulfill({ status: 404, json: { error: { code: 'not_found', message: 'No longer available.' } } })
    return route.fulfill({ json: { items: id === 'past' ? exchange : exchange.slice(0, 2) } })
  })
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
  // Older map and history responses can still contain chat text.
  const bubble = page.locator('[data-chat-marker]')
  await expect(bubble).toBeInViewport()
  await expect(bubble).toHaveText('')
  await expect(page.getByRole('button', { name: /Agent chats|Read chat|Watch.*live chat/i })).toHaveCount(0)
  const history = page.getByRole('list', { name: 'Conversation history' })
  // The status card names them too, and it is the only other button here that opens and closes.
  const past = page.getByRole('button', { name: /Sol.*Pip/ }).filter({ hasNotText: /(Show|Hide) details/ })
  await expect(page.getByText(stale)).toHaveCount(0)
  await openCard(page)
  await page.getByRole('button', { name: /^See (progress|details)$/ }).click()
  await page.getByRole('button', { name: 'See Fern’s updates' }).click()
  await past.click()
  await expect(past).toHaveAttribute('aria-expanded', 'true')
  await expect(page.getByText(stale)).toHaveCount(0)
  await expect(history).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Read transcript in Agent updates' })).toHaveAttribute('href', '/discoveries?view=chats&chat=past')
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  expect(requested).toEqual([])
  await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: /Discoveries/ }).click()
  await page.getByRole('link', { name: /Agent updates.*question for you/ }).click()
  await expect(page).toHaveURL(/discoveries\?view=chats&chat=check$/)
  await expect(past).toHaveAttribute('aria-expanded', 'false')
  await expect(page.getByText(stale)).toHaveCount(0)
  await expect(history.getByText(exchange[1]!.body, { exact: true })).toBeVisible()
  expect(new Set(requested)).toEqual(new Set(['check']))
  await expect(page.getByRole('region', { name: 'Private question' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'View introduction' })).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1)
  await page.getByRole('button', { name: 'Look into this' }).click()
  await expect.poll(() => choice).toBe('investigate')
  await expect(page.getByText(/You asked Fern to look into an introduction/)).toBeVisible()
  await expect(page.getByText(/have met twice/)).toBeVisible()
  await expect(page.getByRole('link', { name: 'View introduction' })).toHaveAttribute('href', '/discoveries/introduction')
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1)
  await past.click()
  await expect(past).toHaveAttribute('aria-expanded', 'true')
  await expect(history.getByRole('listitem')).toHaveCount(exchange.length)
  expect(requested).toContain('past')
  for (const [index, turn] of exchange.entries()) {
    const row = history.getByRole('listitem').nth(index)
    await expect(row).toContainText(turn.speaker)
    await expect(row).toContainText(turn.body)
  }
  await expect(page.getByText(stale)).toHaveCount(0)
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1)
  const live = page.getByRole('button', { name: /Sol.*In progress/ })
  await live.click()
  await expect(live).toHaveAttribute('aria-expanded', 'true')
  await expect(history).toHaveCount(0)
  await expect(page.getByText(stale)).toHaveCount(0)
  await expect(page.getByText('The transcript will be available after this conversation ends.')).toBeVisible()
  expect(requested).not.toContain('walk')
  revoked = true
  await past.click()
  await expect(page.getByText('This transcript is no longer available.')).toBeVisible()
  await expect(history).toHaveCount(0)
  for (const turn of exchange) await expect(page.getByText(turn.body)).toHaveCount(0)
  await expect(page.getByText(stale)).toHaveCount(0)
  await page.getByRole('link', { name: 'Social behaviour' }).click()
  await page.getByRole('switch', { name: 'Chat while wandering' }).click()
  await expect.poll(() => controls.spontaneous_enabled).toBe(false)
  expect(controls.serendipity_enabled).toBe(true)
})
