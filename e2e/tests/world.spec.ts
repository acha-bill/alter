import { expectAccessible } from '../support/axe'
import { expect, test } from '../support/fixtures'
import { newestLink } from '../support/mail'
import { signUp } from '../support/member'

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
