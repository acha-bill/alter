import { expect, test, type Page } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { discovery, intention } from '../support/discover'
import { chat, connectionTo, enter, group, people, report, uid } from '../support/relate'

async function member(page: Page) {
  const world = await enter(page, {
    intentions: [intention(1), intention(2, { status: 'draft' })], discoveries: [discovery(61)], chats: [chat(1)],
    groups: [group(400, { members: [people.daniel, people.priya], joined_count: 3 })],
    connections: [connectionTo(1001, people.daniel)], reports: [report(700)],
  })
  world.me.role = 'moderator'
  world.agent.personality_id = 'warm_encourager'
  const catalog = await (await page.request.get('/v1/catalog')).json()
  await page.route('**/v1/catalog', route => route.fulfill({ json: catalog }))
  await page.route('**/v1/world', route => route.fulfill({ json: { agent: world.agent, activity: { state: 'home', district: 'home', text: 'At home.' }, neighbours: [], last_seq: 0 } }))
  for (const path of ['disclosure/requests', 'agent/messages**', 'memories']) {
    await page.route(`**/v1/${path}`, route => route.fulfill({ json: { items: [], next_cursor: null } }))
  }
}

const routes = {
  agent: ['/agent', '/agent?tab=interests', '/agent?tab=requests', '/agent?tab=look'],
  discovery: ['/discoveries', `/discoveries/${uid(61)}`, '/intentions', '/intentions/new', `/intentions/${uid(1)}`, `/intentions/${uid(1)}/edit`],
  people: ['/chats', `/chats/${uid(1)}`, '/groups', '/groups/new', `/groups/${uid(400)}`],
  account: ['/notifications', '/notifications/reminders', '/billing', '/moderation', '/settings'],
  profile: ['/settings/sharing', '/settings/profile', '/settings/area', '/settings/discoverability', '/settings/notifications'],
  privacy: ['/settings/blocked', '/settings/data', '/settings/devices', '/settings/delete', '/settings/nonsense'],
}

for (const [area, paths] of Object.entries(routes)) {
  test(`${area} pages have one main landmark, named controls and no horizontal scrolling`, async ({ page }, info) => {
    test.setTimeout(90_000)
    await member(page)
    const phone = info.project.name === 'phone'
    await page.emulateMedia({ reducedMotion: 'reduce' })
    for (const path of paths) await test.step(path, async () => {
      if (phone) await page.setViewportSize({ width: 320, height: 640 })
      await page.goto(path)
      await expect(page.locator('h1')).toHaveCount(1)
      await page.waitForLoadState('networkidle')
      await expect(page.getByRole('main')).toHaveCount(1)
      await expect(page.locator('h1')).not.toHaveText(/This page broke|Say Hi For Me did not start/)
      await expectAccessible(page)
      const overflow = () => page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
      expect.soft(await overflow(), path).toBeLessThanOrEqual(0)
      if (phone) {
        await page.setViewportSize({ width: 390, height: 844 })
        await page.evaluate(async () => {
          document.documentElement.style.fontSize = '200%'
          await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
        })
        await expect(page.locator('html')).toHaveCSS('font-size', '32px')
        if (path === '/agent' || path === `/chats/${uid(1)}`) {
          const messages = page.getByRole('region', { name: /Messages with/ })
          expect.soft(await messages.evaluate(element => element.clientHeight)).toBeGreaterThanOrEqual(96)
        }
        expect.soft(await overflow(), `${path} at 200% text`).toBeLessThanOrEqual(0)
      }
    })
  })
}

test('keyboard users can skip navigation and open the sharing and conduct links', async ({ page }) => {
  await member(page)
  await page.goto('/settings')
  await expect(page.getByRole('heading', { name: 'Settings', exact: true })).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('link', { name: 'Skip to content' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('main')).toBeFocused()
  await page.getByRole('link', { name: 'Community guidelines' }).press('Enter')
  await expect(page).toHaveURL(/\/terms#community-guidelines$/)
  await expect(page.getByRole('heading', { name: 'How to treat people' })).toBeInViewport()
  await page.goto(`/intentions/${uid(2)}`)
  await page.getByRole('link', { name: 'Change what I may share' }).press('Enter')
  await expect(page).toHaveURL(/\/settings\/sharing$/)
  await page.getByRole('button', { name: 'What other agents can hear' }).press('Enter')
  await expect(page.getByRole('dialog', { name: 'What other agents can hear' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toHaveCount(0)
})
