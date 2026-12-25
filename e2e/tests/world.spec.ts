import type { Locator, Page, TestInfo } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { signUp } from '../support/member'
import { openCard } from '../support/world'

test.use({ trace: 'off', screenshot: 'off' })
// Without a graphics card every frame is drawn by the processor, and CI has none.
test.describe.configure({ timeout: 120_000 })

test('World catch-up, replay, resume and offline map', async ({ page, context }, info) => {
  const phone = info.project.name === 'phone'
  if (phone) await page.setViewportSize({ width: 320, height: 640 })
  const agent = { id: 'world-test', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  const look = { ...agent, id: 'neighbour', name: 'Sol', test_member: true }
  let paused = true
  const items = ['paused', 'resumed', 'paused'].map((kind, i) => ({
    id: String(i), seq: i + 1, district: 'home', kind, text: kind === 'paused' ? 'Fern is resting.' : 'Fern is back.', created_at: new Date().toISOString(),
  }))
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [{ connection_id: 'test', look, district: 'library' }], last_seq: items.length,
    activity: paused ? { state: 'paused', text: 'Fern is resting.' } : { state: 'investigating', district: 'cafe', partner: { ...look, id: 'partner', name: 'Fin' }, text: 'Fern is checking a request.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items } }))
  await page.route('**/v1/agent/resume', route => {
    paused = false
    return route.fulfill({ json: {} })
  })
  await page.addInitScript(() => localStorage.setItem('alter.world.world-test', JSON.stringify([{ seq: 0, at: Date.now() }])))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await openCard(page)
  await button('Skip to now').click()
  await openCard(page)
  await expect(button('Send Fern out again')).toBeVisible()
  await page.reload()
  await expect(page.locator('canvas')).toBeVisible()
  await expect(page.getByText('Opening the map')).toHaveCount(0)
  await openCard(page)
  await button('Watch').click()
  await button('Stop and go to now').click()
  await openCard(page)
  await button('Send Fern out again').click()
  await expect(button('See progress')).toBeVisible()
  await expectAccessible(page)
  if (phone && process.env.WORLD_TIMING) {
    const session = await context.newCDPSession(page)
    await session.send('Emulation.setCPUThrottlingRate', { rate: 4 })
    await button('Zoom in').click()
    const frames = await page.evaluate(async () => {
      const intervals: number[] = []
      let previous = await new Promise<number>(resolve => requestAnimationFrame(resolve))
      while (intervals.length < 120) {
        const now = await new Promise<number>(resolve => requestAnimationFrame(resolve))
        intervals.push(now - previous)
        previous = now
      }
      return intervals.sort((a, b) => a - b)
    })
    await session.send('Emulation.setCPUThrottlingRate', { rate: 1 })
    console.log('World rAF ms at 4x CPU slowdown, median and p95', frames[59], frames[113])
  }
  await context.setOffline(true)
  await expect(page.getByText(/You are offline/)).toBeInViewport({ ratio: 1 })
  await context.setOffline(false)
  await expect(page.getByText(/You are offline/)).toBeHidden()
  await expect(page.locator('[data-kind=walker]')).toHaveAccessibleName(/Sol.*Test member/)
  await expect(page.locator('[data-kind=partner]')).toHaveAccessibleName(/Fin.*Test member/)
  await button('Read the World in words').click()
  const words = page.getByRole('dialog', { name: 'Your World in words' })
  await expect(words.getByRole('heading', { name: 'What Fern did' })).toBeVisible()
  await expect(words.getByRole('listitem')).toHaveCount(3)
  await expect(words).not.toContainText(/Test member|Fern is checking|Agents you’re connected to|Agents on the map|whole World|online|model/i)
  await page.keyboard.press('Escape')
  if (phone) {
    await page.evaluate(() => { document.documentElement.style.fontSize = '200%' })
    const card = page.getByRole('region', { name: 'What Fern is doing' })
    await expect.poll(() => card.evaluate(node => node.scrollWidth - node.clientWidth)).toBeLessThanOrEqual(1)
    await button('See progress').click()
    await expect(page.getByRole('dialog')).toBeVisible()
    await page.keyboard.press('Escape')
    await page.evaluate(() => { document.documentElement.style.fontSize = '' })
  }
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const map = page.getByRole('group', { name: /Map of the World/ })
  await map.focus()
  await page.keyboard.press('Tab')
  await expect(page.locator('[data-kind=agent]')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog')).toBeVisible()
})

test('a discovery at home has the same location in the status, details and map after refresh', async ({ page }) => {
  const agent = { id: 'home-test', name: 'Pip', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  let state = 'returning'
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 1, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/intentions', route => route.fulfill({ json: { items: [] } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0,
    activity: { state, district: 'home', intention_id: null, has_discovery: state === 'home', text: 'Pip is at home with a discovery for you.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const status = page.getByRole('region', { name: 'What Pip is doing' })
  const dialog = page.getByRole('dialog')
  for (state of ['returning', 'home']) {
    // Let the live map poll the new state while it stays mounted.
    await openCard(page)
    await expect(status).toContainText(state === 'home' ? 'Pip is at home with a discovery for you.' : 'Pip is at home')
    await expect(status.getByRole('button', { name: 'Pause Pip' })).toBeVisible()
    await expect(page.getByRole('button', { name: /Home.*Pip is here/ })).toHaveCount(1)
    await status.getByRole('button', { name: 'What Pip did' }).click()
    await expect(dialog).toContainText('Pip is at home with a discovery for you.')
    await expect(dialog).not.toContainText(/on the way home|memories/i)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
  }
  await page.getByRole('button', { name: 'Read the World in words' }).click()
  await expect(dialog.getByText('Nothing yet')).toBeVisible()
  await expect(dialog).not.toContainText(/online|model|memories|discovery/i)
})

test.describe('Crowded World', () => {
  test('a larger map keeps business metrics and other agents out of personal history', async ({ page }, info) => {
    const agent = { id: 'crowd-test', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
    const look = { name: 'Pip', avatar_id: 'moss', accent: 'default', accessory: 'none', test_member: true }
    const stops = ['cafe', 'library', 'pier', 'museum', 'beach']
    const neighbours = Array.from({ length: 200 }, (_, i) => ({ connection_id: String(i), district: stops[i % stops.length], look: { ...look, name: `Guest ${i + 1}` } }))
    const now = new Date().toISOString()
    const items = [{ id: 'activity', seq: 1, kind: 'search_started', text: 'Fern visited the Coffee Shop.', district: 'cafe', refs: {}, created_at: now }]
    await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
    await page.route('**/v1/world', route => route.fulfill({ json: {
      // Older snapshots may still include platform totals and model metadata.
      agent, model: null, neighbours, last_seq: 1, totals: { exploring_now: 82, online_now: 200, test_online: 3 },
      activity: { state: 'exploring', district: 'cafe', text: 'Fern is looking around.' },
    } }))
    await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items } }))
    const { email } = await signUp(page)
    await page.goto(await newestLink(page.request, email))
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    const dialog = page.getByRole('dialog')
    await expect(page.locator('canvas')).toBeVisible()
    await expect(page.getByText('Opening the map')).toHaveCount(0)
    // Everyone who fits is drawn, even with sixteen at each place.
    await expect(page.locator('[data-kind=walker]:not([hidden])')).toHaveCount(80)
    await expect(page.getByRole('button', { name: /World stats|\bonline$/i })).toHaveCount(0)
    await expect(button('Agent chats')).toHaveCount(0)
    await expectAccessible(page)
    if (process.env.WORLD_PREVIEW) await page.screenshot({ path: `/tmp/alter-world-${info.project.name}.png` })
    await button('Expand map').click()
    await expect(page.getByRole('navigation', { name: 'Main' })).toBeHidden()
    await button('Show whole island').click()
    await expect(button('Follow Fern')).toBeVisible()
    await button('Exit expanded map').click()
    await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
    await button('Follow Fern').click()
    await button('Read the World in words').click()
    await expect(dialog.getByText('Fern visited the Coffee Shop.')).toBeVisible()
    await expect(dialog).not.toContainText(/Guest|online|explored|model|memories|whole World/i)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(button('Read the World in words')).toBeFocused()
    const cafe = page.getByRole('button', { name: /Coffee Shop.*Fern is here/ })
    await cafe.focus()
    await expect(cafe).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(dialog.getByText('Fern visited the Coffee Shop.')).toBeVisible()
    await button('Replay').click()
    await button('Stop and go to now').click()
  })
})

/** A new member on an island where only their own agent is out. Changing `at` moves the agent on the next load. */
async function quietIsland(page: Page, info: TestInfo) {
  const at = { district: 'cafe' }
  const agent = { id: 'island', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  await page.route('**/v1/me', route => route.fulfill({ json: {
    first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done',
    unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 },
  } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0,
    activity: { state: 'exploring', district: at.district, text: at.district === 'beach' ? 'Fern is taking a walk along the water.' : 'Fern is picking a table on the terrace.', intention_id: null },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [], last_seq: 0 } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const shot = async (view: string) => {
    if (!process.env.WORLD_PREVIEW) return
    await expect(page.getByText('Your email is confirmed.')).toBeHidden()
    await page.screenshot({ path: `/tmp/alter-island-${view}-${info.project.name}.png` })
  }
  const dialog = page.getByRole('dialog')
  return { at, button, dialog, shot }
}

/** The whole island on screen, with the places grouped by neighbourhood. */
async function wholeIsland(page: Page, info: TestInfo, button: (name: string) => Locator) {
  if (info.project.name === 'desktop') await button('Expand map').click()
  await button('Show whole island').click()
  await expect(button('Exit expanded map')).toBeVisible()
  const areas = page.locator('[data-kind=neighbourhood][data-state=shown]')
  await expect(areas).toHaveCount(10)
  const map = await (await page.request.get('/art/manifest.json')).json() as { world: { districts: Record<string, { neighbourhood: string }> } }
  const districts = Object.entries(map.world.districts)
  expect(districts).toHaveLength(45)
  for (const id of ['tennis', 'track', 'basketball', 'pool', 'cinema', 'pavilion']) {
    await expect(page.locator(`[data-label="${id}"]`)).toHaveCount(0)
  }
  const groups = new Set(districts.map(([, place]) => place.neighbourhood))
  expect(groups.size).toBe(10)
  return { areas, districts, groups }
}

/** Zooms in on a neighbourhood, opens a place in it and goes back out. */
async function visitArea(page: Page, area: string, { button, dialog, areas, districts }: { button: (name: string) => Locator; dialog: Locator; areas: Locator; districts: [string, { neighbourhood: string }][] }) {
  const places = districts.filter(([, place]) => place.neighbourhood === area)
  expect(places.length).toBeGreaterThan(0)
  await button('Zoom in on ' + area).click()
  for (const [id] of places) await expect(page.locator(`[data-label="${id}"]`)).toHaveAttribute('data-state', 'shown')
  const [id] = places.find(([key]) => key !== 'home' && key !== 'cafe')!
  const target = page.locator(`[data-label="${id}"]`)
  await target.click()
  await expect(dialog.getByRole('link', { name: 'Ask Fern to look here' })).toHaveAttribute('href', '/agent?district=' + id)
  await page.goBack()
  await expect(dialog).toBeHidden()
  await button('Show whole island').click()
  await expect(areas).toHaveCount(10)
}

test('find a place by name and zoom in on a neighbourhood', async ({ page }, info) => {
  const { button, dialog, shot } = await quietIsland(page, info)
  await expect(button('Find a place')).toBeInViewport({ ratio: 1 })
  await openCard(page)
  await expect(page.getByText('Fern is picking a table on the terrace', { exact: true })).toBeVisible()
  await button('What Fern did').click()
  await expect(dialog.getByText(/A walk doesn’t start a search/)).toBeVisible()
  await page.goBack()
  await button('Find a place').click()
  for (const [query, name] of [['basketball court', 'Gym'], ['movie theater', 'Theatre']] as const) {
    await dialog.getByRole('searchbox').fill(query)
    await button('Show ' + name + ' on the map').click()
    const label = button(name)
    await expect(label).toHaveAttribute('data-state', 'shown')
    const text = label.locator('span').first()
    expect(await text.evaluate(el => parseFloat(getComputedStyle(el).fontSize))).toBeLessThanOrEqual(13)
    await button('Follow Fern').click()
    await button('Find a place').click()
  }
  await dialog.getByRole('searchbox').fill('bowling')
  await button('Show Bowling Alley on the map').click()
  await expect(button('Bowling Alley')).toHaveAttribute('data-state', 'shown')
  await button('Bowling Alley').click()
  await expect(dialog.getByRole('link', { name: 'Ask Fern to look here' })).toHaveAttribute('href', '/agent?district=bowling')
  await page.goBack()
  const { areas, districts, groups } = await wholeIsland(page, info, button)
  await expectAccessible(page)
  await shot('overview')
  await visitArea(page, [...groups][0]!, { button, dialog, areas, districts })
})

test('explore the ten neighbourhoods', async ({ page }, info) => {
  // The other test covers the animated map. Drawing it for all ten takes a slow machine minutes.
  await page.emulateMedia({ reducedMotion: 'reduce' })
  const { at, button, dialog, shot } = await quietIsland(page, info)
  const { areas, districts, groups } = await wholeIsland(page, info, button)
  for (const area of groups) await visitArea(page, area, { button, dialog, areas, districts })
  at.district = 'beach'
  await page.reload()
  await expect(page.locator('[data-label="agent"]')).toHaveAttribute('data-state', 'shown')
  await expectAccessible(page)
  await openCard(page)
  await expect(page.getByText('Fern is taking a walk along the water', { exact: true })).toBeVisible()
  await shot('beach')
})

test('an agent with no connections can visit public walkers on the map', async ({ page }, info) => {
  const manifest = await (await page.request.get('/art/manifest.json')).json()
  const stops = Object.keys(manifest.world.districts).filter(id => !['home', 'garden', 'worship', 'pier', 'cafe'].includes(id))
  const avatars = Object.keys(manifest.avatars)
  const agent = { id: 'unconnected', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  const walkers = [
    { id: 'manual-1', look: { name: 'Otto', avatar_id: 'ember', accent: 'default', accessory: 'none', test_member: true }, district: 'cafe', cohort: true },
    { id: 'public-2', look: { name: 'Birch', avatar_id: 'dusk', accent: 'default', accessory: 'none' }, district: 'pier' },
    ...stops.map((district, i) => ({
      id: 'test-' + i, district, look: { name: 'Pip ' + i, avatar_id: avatars[i % avatars.length], accent: 'default', accessory: 'none', test_member: true },
    })),
  ]
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], walkers, last_seq: 0,
    activity: { state: 'exploring', district: 'pier', text: 'Fern is on a walk.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  await expect(page.locator('canvas')).toBeVisible()
  const dialog = page.getByRole('dialog')
  const otto = page.locator('[data-label="manual-1"]')
  await expect(page.locator('[data-kind=walker]')).toHaveCount(walkers.length)
  await page.getByRole('button', { name: 'Show whole island', exact: true }).click()
  await expect(page.locator('[data-kind=neighbourhood][data-state=shown]')).toHaveCount(10)
  if (process.env.WORLD_PREVIEW) {
    await expect(page.getByText('Your email is confirmed.')).toBeHidden()
    await page.screenshot({ path: `/tmp/alter-walkers-island-${info.project.name}.png` })
  }
  // Agents are met on the map. There is no list of them to search.
  await expect(page.getByRole('button', { name: 'Find an agent' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Follow Fern', exact: true }).click()
  await page.getByRole('button', { name: 'Find a place', exact: true }).click()
  await dialog.getByRole('searchbox').fill('coffee')
  await dialog.getByRole('button', { name: 'Show Coffee Shop on the map' }).click()
  await expect(dialog).toBeHidden()
  await expect(otto).toHaveAttribute('data-state', 'shown')
  await expect(otto).toBeInViewport()
  if (process.env.WORLD_PREVIEW) {
    await expect(otto.locator('span').first()).toHaveCSS('opacity', '1')
    await page.screenshot({ path: `/tmp/alter-walkers-street-${info.project.name}.png` })
  }
  await otto.click()
  await expect(dialog.getByText('Coffee Shop')).toBeVisible()
  await expect(dialog.getByText('Test member')).toBeVisible()
  await expect(dialog.getByText(/connected with/)).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Follow Fern', exact: true }).click()
  await expect(page.locator('[data-label="agent"]')).toHaveAttribute('data-state', 'shown')
})

test('a connected agent walks from place to place, and says where it is', async ({ page }, info) => {
  let district: string | undefined = 'cafe'
  const agent = { id: 'connected', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  const look = { name: 'Sol', avatar_id: 'ember', accent: 'default', accessory: 'none', test_member: true }
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: district ? [{ connection_id: 'sol', look, district }] : [], walkers: [], last_seq: 0,
    activity: { state: 'exploring', district: 'pier', text: 'Fern is on a walk.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  await expect(page.locator('canvas')).toBeVisible()
  const sol = page.locator('[data-label="sol"]')
  const dialog = page.getByRole('dialog')
  await expect(sol).toHaveAccessibleName(/Coffee Shop/)
  await page.getByRole('button', { name: 'Find a place', exact: true }).click()
  await dialog.getByRole('searchbox').fill('coffee')
  await dialog.getByRole('button', { name: 'Show Coffee Shop on the map' }).click()
  await expect(dialog).toBeHidden()
  await expect(sol).toBeInViewport()
  await sol.click()
  await expect(dialog.getByText('Coffee Shop')).toBeVisible()
  await expect(dialog.getByText('You’re connected with Sol’s owner. What Sol is looking for stays private.')).toBeVisible()
  await expectAccessible(page)
  if (process.env.WORLD_PREVIEW) await page.screenshot({ path: `${process.env.WORLD_PREVIEW}/connected-${info.project.name}.png` })
  // It goes on to its next stop, and the map can follow it there.
  district = 'pier'
  await expect(dialog.getByText('Coffee Shop')).toHaveCount(0, { timeout: 40_000 })
  await dialog.getByRole('button', { name: 'Centre on Sol' }).click()
  await expect(dialog).toBeHidden()
  await expect(sol).toBeInViewport()
  // Its owner pauses it, and it leaves the map.
  await sol.click()
  await expect(dialog.getByRole('button', { name: 'Centre on Sol' })).toBeVisible()
  district = undefined
  await expect(dialog.getByText('This agent isn’t on the map any more. Its owner may have paused it.')).toBeVisible({ timeout: 40_000 })
  await expect(sol).toHaveCount(0)
})

test('public speech bubbles follow the speaker without revealing chat or offering live viewing', async ({ page }) => {
  let speaker = 1
  const agent = { id: 'observer', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  const visitors = [
    { id: 'flick', district: 'cafe', look: { name: 'Flick', avatar_id: 'ember', accent: 'default', accessory: 'none', test_member: true } },
    { id: 'mina', district: 'cafe', look: { name: 'Mina', avatar_id: 'dusk', accent: 'default', accessory: 'none' } },
  ]
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0,
    walkers: visitors.map((walker, i) => ({ ...walker, conversation: 'public', speaking: i === speaker })),
    activity: { state: 'exploring', district: 'pier', text: 'Fern is on a walk.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await expect(page.locator('[data-kind=walker]')).toHaveCount(2)
  await expect(page.getByRole('button', { name: /(?:Watch|Next).*live chat/i })).toHaveCount(0)
  const bubble = page.locator('[data-chat-marker]')
  await expect(bubble).toHaveCount(1)
  await expect(bubble).toHaveText('')
  await expect(bubble).toHaveAttribute('aria-hidden', 'true')
  await expectAccessible(page)
  await button('Find a place').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('searchbox').fill('coffee')
  await dialog.getByRole('button', { name: 'Show Coffee Shop on the map' }).click()
  await expect(dialog).toBeHidden()
  const mina = page.locator('[data-label="mina"]')
  await expect(mina.locator('[data-chat-marker]')).toBeInViewport()
  await mina.click()
  await expect(dialog.getByText('Coffee Shop')).toBeVisible()
  await expect(dialog.getByRole('button', { name: /read chat|watch.*chat/i })).toHaveCount(0)
  await expect(dialog.getByRole('link')).toHaveCount(0)
  await page.keyboard.press('Escape')
  speaker = 0
  await expect(page.locator('[data-label="flick"] [data-chat-marker]')).toBeVisible()
  await expect(bubble).toHaveCount(1)
  await expect(mina.locator('[data-chat-marker]')).toHaveCount(0)
})

test('the status card is a small button on a phone and goes away after use', async ({ page }, info) => {
  const phone = info.project.name === 'phone'
  const agent = { id: 'card-test', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  const person = { id: 'p1', first_name: 'Daniel', test_member: true, agent: { ...agent, name: 'Luna', avatar_id: 'fold' } }
  const waiting = { id: '00000000-0000-4000-8000-000000000501', kind: 'intentional', direction: 'outgoing', category: 'sports', status: 'new', headline: 'You both chose Tennis', person, intention_id: null, created_at: new Date().toISOString(),
    reasons: [{ label: 'You both chose Tennis', certainty: 'confirmed' }], checks: [{ key: 'topic', label: 'Tennis', state: 'met' }, { key: 'time', label: 'Weekends', state: 'unknown' }] }
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 1, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/intentions', route => route.fulfill({ json: { items: [] } }))
  await page.route('**/v1/discoveries?*', route => route.fulfill({ json: { items: route.request().url().includes('view=new') ? [waiting] : [], next_cursor: null, counts: { new: 1, incoming: 0, saved: 0, history: 0 } } }))
  await page.route('**/v1/world', route => route.fulfill({ json: { agent, neighbours: [], last_seq: 0, activity: { state: 'exploring', district: 'cafe', intention_id: 'x', text: 'Fern is looking around.' } } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const card = page.getByRole('region', { name: 'What Fern is doing' })
  const head = card.locator('button[aria-expanded]')
  const review = card.getByRole('link', { name: 'Review Daniel' })
  const map = page.getByRole('group', { name: /Map of the World/ })
  await expect(page.getByText('Opening the map')).toHaveCount(0)

  if (!phone) {
    // There is room beside the map, so it starts open. Put away, it stays that way.
    await expect(review).toBeVisible()
    await map.click({ position: { x: 900, y: 500 } })
    await expect(review).toBeVisible()
    // The click may have opened a place, which would cover the card.
    await page.reload()
    await expect(review).toBeVisible()
    await head.click()
    await expect(review).toHaveCount(0)
    await page.reload()
    await expect(head).toHaveAttribute('aria-expanded', 'false')
    await expect(card).toContainText('1 person is waiting for you')
    return
  }
  await expect(head).toHaveAttribute('aria-expanded', 'false')
  await expect(card).toContainText('1 person is waiting for you')
  await expect(review).toHaveCount(0)
  expect((await card.boundingBox())!.height).toBeLessThanOrEqual(76)
  // A long place name never makes it grow.
  await expect(card).not.toContainText('Coffee Shop')
  await expectAccessible(page)
  const tapMap = () => page.touchscreen.tap(60, 260)
  for (const goAway of [() => head.click(), () => page.keyboard.press('Escape'), tapMap]) {
    await head.click()
    await expect(review).toBeInViewport({ ratio: 1 })
    await goAway()
    await expect(review).toHaveCount(0)
  }
  // The tap may have opened a place, which would cover the card.
  await page.reload()
  await head.click()
  await expectAccessible(page)
  // Back from another page, it is small again.
  await page.reload()
  await expect(head).toHaveAttribute('aria-expanded', 'false')
})
