import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll } from '../support/me'

const name = 'Say Hi For Me'

test('the public name fits beside sign-in and matches installed and offline pages', async ({ page, request }) => {
  await page.goto('/')
  await expect(page).toHaveTitle(/^Say Hi For Me \|/)
  await expect(page.locator('meta[name="application-name"]')).toHaveAttribute('content', name)
  await expect(page.locator('meta[name="apple-mobile-web-app-title"]')).toHaveAttribute('content', name)
  const header = page.getByRole('banner')
  const brand = header.getByRole('link', { name, exact: true })
  const signIn = header.getByRole('link', { name: 'Sign in' })
  await expect(brand).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
  for (const width of [320, 768, page.viewportSize()!.width]) {
    await page.setViewportSize({ width, height: 844 })
    await expectNoSidewaysScroll(page)
    const [mark, action] = await Promise.all([brand.boundingBox(), signIn.boundingBox()])
    expect(mark!.x + mark!.width).toBeLessThan(action!.x)
    expect(mark!.y + mark!.height / 2).toBeCloseTo(action!.y + action!.height / 2, 0)
  }
  await expect(page.getByRole('contentinfo').getByRole('link', { name, exact: true })).toBeVisible()
  const manifest = await request.get('/manifest.webmanifest')
  expect(await manifest.json()).toMatchObject({ name, short_name: name, id: '/world', start_url: '/world' })
  await page.goto('/offline.html')
  await expect(page).toHaveTitle(`You are offline · ${name}`)
})
