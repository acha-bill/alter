import { expectAccessible } from '../support/axe'
import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { signUp } from '../support/member'

test.use({ trace: 'off', screenshot: 'off' })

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
    agent, neighbours: [{ connection_id: 'test', look }], last_seq: items.length, totals: { exploring_now: null },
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
  await button('Skip to now').click()
  await expect(button('Send Fern out again')).toBeVisible()
  await page.reload()
  await expect(page.locator('canvas')).toBeVisible()
  await expect(page.getByText('Opening the map')).toHaveCount(0)
  await button('Watch').click()
  await button('Stop and go to now').click()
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
  await expect(page.locator('[data-kind=neighbour]')).toHaveAccessibleName(/Sol.*Test member/)
  await expect(page.locator('[data-kind=partner]')).toHaveAccessibleName(/Fin.*Test member/)
  await button('Read the World in words').click()
  await expect(page.getByRole('dialog').getByText(/Test member/)).toHaveCount(2)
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

test.describe('Crowded World', () => {
  test('a larger map, online agents and permission-aware conversations', async ({ page }, info) => {
    const phone = info.project.name === 'phone'
    const agent = { id: 'crowd-test', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
    const look = { name: 'Pip', avatar_id: 'moss', accent: 'default', accessory: 'none', test_member: true }
    const neighbours = Array.from({ length: 200 }, (_, i) => ({ connection_id: String(i), look: { ...look, name: `Guest ${i + 1}` } }))
    const now = new Date().toISOString()
    const items = [{ id: 'activity', seq: 1, kind: 'search_started', text: 'Fern visited the Coffee Shop.', district: 'cafe', refs: {}, created_at: now }]
    const turn = crypto.randomUUID()
    let available = true
    await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
    await page.route('**/v1/world', route => route.fulfill({ json: {
      agent, model: null, neighbours, last_seq: 1, totals: { exploring_now: 82, online_now: 200, test_online: 3 },
      activity: { state: 'exploring', district: 'cafe', text: 'Fern is looking around.' },
    } }))
    await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items } }))
    await page.route('**/v1/world/conversations', route => route.fulfill({ json: { items: available ? [{
      id: 'one', partner: look, district: 'library', status: 'ready', updated_at: now, discovery_id: 'discovery',
      checks: [{ key: 'language', label: 'Shared language', state: 'met' }],
      exchange: [
        { from: 'mine', kind: 'question', body: null, created_at: now, certainty: 'unknown' },
        { from: 'theirs', kind: 'answer', body: turn, created_at: now, certainty: 'confirmed' },
      ],
    }] : [] } }))
    const { email } = await signUp(page)
    await page.goto(await newestLink(page.request, email))
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    const dialog = page.getByRole('dialog')
    await expect(page.locator('canvas')).toBeVisible()
    await expect(page.getByText('Opening the map')).toHaveCount(0)
    const actors = page.locator('[data-kind=neighbour]')
    await expect.poll(() => actors.count()).toBeGreaterThan(0)
    expect(await actors.count()).toBeLessThanOrEqual(phone ? 8 : 14)
    await expect(button('200 online')).toBeInViewport({ ratio: 1 })
    await expect(button('Agent chats')).toBeInViewport({ ratio: 1 })
    await expectAccessible(page)
    if (process.env.WORLD_PREVIEW) await page.screenshot({ path: `/tmp/alter-world-${info.project.name}.png` })
    await button('Expand map').click()
    await expect(page.getByRole('navigation', { name: 'Main' })).toBeHidden()
    await button('Show whole island').click()
    await expect(button('Follow Fern')).toBeVisible()
    await button('Exit expanded map').click()
    await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
    await button('Follow Fern').click()
    await button('200 online').click()
    await expect(dialog.getByText('82')).toBeVisible()
    await expect(dialog.getByText(/even when their owners close Alter/)).toBeVisible()
    await expect(dialog.getByText(/No language model/)).toBeVisible()
    await expect(dialog.getByRole('link', { name: /memories/ })).toHaveAttribute('href', '/agent?tab=memories')
    await page.keyboard.press('Escape')
    await button('Agent chats').click()
    await dialog.getByRole('button', { name: /Pip.*Introduction ready/ }).click()
    await expect(dialog.getByText('Fern asked a question')).toBeVisible()
    await expect(dialog.getByText(/Some messages are private/)).toBeVisible()
    await expect(dialog.getByText(turn)).toBeVisible()
    await expect(dialog.getByText('Shared language')).toBeVisible()
    await expect(dialog.getByRole('link', { name: 'View introduction' })).toHaveAttribute('href', '/discoveries/discovery')
    await expectAccessible(page)
    await button('Show Public Library on the map').click()
    await expect(button('Follow Fern')).toBeVisible()
    available = false
    await button('Agent chats').click()
    await expect(dialog.getByText(/No conversations to show/)).toBeVisible()
    await expect(dialog.getByText(turn)).toHaveCount(0)
    await page.keyboard.press('Escape')
    await expect(dialog).toBeHidden()
    await expect(button('Agent chats')).toBeFocused()
    const cafe = page.getByRole('button', { name: /Coffee Shop.*Fern is here/ })
    await cafe.focus()
    await expect(cafe).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(dialog.getByText('Fern visited the Coffee Shop.')).toBeVisible()
    await button('Replay').click()
    await button('Stop and go to now').click()
  })
})

test('explore the ten neighbourhoods and find a place by name', async ({ page }, info) => {
  test.setTimeout(90_000)
  const agent = { id: 'island', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  let district = 'cafe'
  await page.route('**/v1/me', route => route.fulfill({ json: {
    first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done',
    unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 },
  } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0, totals: { exploring_now: null, online_now: 1 },
    activity: { state: 'exploring', district, text: district === 'beach' ? 'Fern is taking a walk along the water.' : 'Fern is picking a table on the terrace.', intention_id: null },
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
  await expect(button('Find a place')).toBeInViewport({ ratio: 1 })
  await expect(page.getByText('Fern is picking a table on the terrace', { exact: true })).toBeVisible()
  await button('See details').click()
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
  if (info.project.name === 'desktop') await button('Expand map').click()
  await button('Show whole island').click()
  await expect(button('Exit expanded map')).toBeVisible()
  const areas = page.locator('[data-kind=neighbourhood][data-state=shown]')
  await expect(areas).toHaveCount(10)
  await expectAccessible(page)
  await shot('overview')
  const map = await (await page.request.get('/art/manifest.json')).json() as { world: { districts: Record<string, { neighbourhood: string }> } }
  const districts = Object.entries(map.world.districts)
  expect(districts).toHaveLength(45)
  for (const id of ['tennis', 'track', 'basketball', 'pool', 'cinema', 'pavilion']) {
    await expect(page.locator(`[data-label="${id}"]`)).toHaveCount(0)
  }
  const groups = new Set(districts.map(([, place]) => place.neighbourhood))
  expect(groups.size).toBe(10)
  for (const area of groups) {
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
  district = 'beach'
  await page.reload()
  await expect(page.locator('[data-label="agent"]')).toHaveAttribute('data-state', 'shown')
  await expectAccessible(page)
  await expect(page.getByText('Fern is taking a walk along the water', { exact: true })).toBeVisible()
  await shot('beach')
})

test('an agent with no connections can find and visit public walkers', async ({ page }, info) => {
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
    agent, neighbours: [], walkers, last_seq: 0, totals: { exploring_now: null, online_now: 81, test_online: 71, cohort_online: 25 },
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
  await page.getByRole('button', { name: '81 online', exact: true }).click()
  for (const n of [10, 25, 46]) await expect(dialog.getByText(String(n), { exact: true })).toBeVisible()
  await dialog.getByRole('searchbox').fill('otto')
  await dialog.getByRole('button', { name: /Show Otto .*Coffee Shop/ }).click()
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

test('a public pair stays on the map and the chat bubble follows published turns', async ({ page, context }, info) => {
  test.setTimeout(65_000)
  const agent = { id: 'observer', name: 'Fern', avatar_id: 'moss', accent: 'default', accessory: 'none' }
  const visitors = [
    { id: 'flick', district: 'cafe', look: { name: 'Flick', avatar_id: 'ember', accent: 'default', accessory: 'none', test_member: true } },
    { id: 'mina', district: 'cafe', look: { name: 'Mina', avatar_id: 'dusk', accent: 'default', accessory: 'none' } },
  ]
  let speaking = -1
  await page.route('**/v1/me', route => route.fulfill({ json: { first_name: 'Sam', timezone: 'UTC', plan: 'free', role: 'member', onboarding_step: 'done', unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 } } }))
  await page.route('**/v1/world', route => route.fulfill({ json: {
    agent, neighbours: [], last_seq: 0, totals: { exploring_now: null, online_now: 21 },
    walkers: visitors.map((walker, i) => speaking < 0 ? walker : { ...walker, conversation: 'public', speaking: i === speaking }),
    activity: { state: 'exploring', district: 'pier', text: 'Fern is on a walk.' },
  } }))
  await page.route('**/v1/world/events?*', route => route.fulfill({ json: { items: [] } }))
  const { email } = await signUp(page)
  await page.goto(await newestLink(page.request, email))
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const watch = button('Watch a live chat')
  const walkers = page.locator('[data-kind=walker]')
  const marker = page.locator('[data-chat-marker]')
  await expect(walkers).toHaveCount(2)
  await expect(watch).toHaveCount(0)
  const first = page.locator('[data-label="flick"]')
  const second = page.locator('[data-label="mina"]')
  await expect(marker).toHaveCount(0)
  speaking = 0
  await watch.click()
  await expect(first.locator('[data-chat-marker]')).toBeInViewport()
  await expect(second).toHaveAccessibleName(/Mina, chatting at Coffee Shop/)
  await expect(walkers).toHaveCount(2)
  await expectAccessible(page)
  if (process.env.WORLD_PREVIEW) {
    await expect(page.getByText('Your email is confirmed.')).toBeHidden()
    await page.screenshot({ path: `/tmp/alter-chat-${info.project.name}.png` })
  }
  speaking = 1
  await expect(second.locator('[data-chat-marker]')).toBeVisible()
  await expect(marker).toHaveCount(1)
  await marker.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('Chatting now')).toBeVisible()
  await expect(dialog.getByText(/Mina is talking with Flick .*Their conversation is private/)).toBeVisible()
  await expect(dialog.getByRole('link')).toHaveCount(0)
  speaking = -1
  await expect(dialog.getByText(/Mina is out for a walk/)).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(watch).toHaveCount(0)
  await expect(walkers).toHaveCount(2)
  await expect(marker).toHaveCount(0)
  speaking = 0
  await expect(watch).toBeVisible()
  await context.setOffline(true)
  await expect(watch).toHaveCount(0)
  await expect(marker).toHaveCount(0)
  await context.setOffline(false)
})
