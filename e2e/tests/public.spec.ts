import { expect, test } from '@playwright/test'
import { expectAccessible } from '../support/axe'
import { enter, expectNoSidewaysScroll } from '../support/me'

const pages = ['/', '/sign-up', '/sign-in', '/check-email', '/forgot-password', '/reset-password', '/auth/confirm', '/terms', '/privacy', '/account-deleted', '/unsubscribe/example', '/kitchen-sink']

for (const path of pages) {
  test(`${path} is accessible, fits and logs no errors`, async ({ page, request }) => {
    const noCatalog = (await request.get('/v1/catalog')).status() === 404
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    page.on('console', (message) => {
      if (message.type() !== 'error') return
      // The landing page works without names from the catalog, which the API does not serve yet.
      if (noCatalog && message.location().url.endsWith('/v1/catalog')) return
      errors.push(`${message.text()} ${message.location().url}`)
    })
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await page.waitForLoadState('networkidle')
    await expectAccessible(page)
    for (const width of [320, page.viewportSize()!.width]) {
      await page.setViewportSize({ width, height: 844 })
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), `overflow at ${width}`).toBeLessThanOrEqual(0)
    }
    if (page.viewportSize()!.width === 390 && path !== '/kitchen-sink') {
      await page.evaluate(async () => {
        document.documentElement.style.fontSize = '200%'
        await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
      })
      await expect(page.locator('html')).toHaveCSS('font-size', '32px')
      expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), 'overflow at 200% text').toBeLessThanOrEqual(0)
    }
    expect(errors).toEqual([])
  })
}

test('the homepage leads to the island and keeps the chosen agent in view after rotation', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Create your account' }).first()).toHaveAttribute('href', '/sign-up')
  await page.getByRole('link', { name: 'Explore the island' }).click()
  await expect(page.getByRole('heading', { name: 'Who would you like to meet?' })).toBeInViewport()
  await expect(page.getByText(/no limit on introductions/)).toBeVisible()
  await page.getByRole('radio', { name: 'Mentors' }).check()
  await expect(page.getByText(/former teacher/)).toBeVisible()
  await page.getByRole('button', { name: 'Next agent' }).click()
  const chosen = page.locator('[data-avatar]:has(input:checked) img')
  for (const width of [900, 320]) {
    await page.setViewportSize({ width, height: 844 })
    // Only up and down. The row of agents has to keep the chosen one in view by itself.
    // The page above can still change height after a rotation, so scroll again until it holds.
    await expect(async () => {
      await page.getByRole('button', { name: 'Next agent' }).evaluate((button) => window.scrollBy({ top: button.getBoundingClientRect().top - 600, behavior: 'instant' }))
      await expect(chosen).toBeInViewport({ ratio: 0.99999, timeout: 1000 })
    }).toPass({ timeout: 15_000 })
  }
})

test('returning members can open their world directly from the homepage', async ({ page }) => {
  await enter(page)
  await page.goto('/')
  await expect(page.getByRole('link', { name: 'Open your World' }).first()).toHaveAttribute('href', '/world')
  await expect(page.getByRole('link', { name: 'Create your account' })).toHaveCount(0)
})

test('the landing map works from the keyboard', async ({ page }) => {
  await page.goto('/')
  const map = page.getByRole('group', { name: 'Places on the island' })
  await map.scrollIntoViewIfNeeded()
  await page.evaluate(() => document.fonts.ready)
  const size = page.viewportSize()!
  for (const width of [320, 390, 768, 1440]) {
    await page.setViewportSize({ width, height: size.height })
    const overlaps = await map.locator('label').evaluateAll(labels => {
      const boxes = labels.map(el => el.getBoundingClientRect())
      return boxes.some((a, i) => boxes.slice(i + 1).some(b => b.left < a.right && b.right > a.left && b.top < a.bottom && b.bottom > a.top))
    })
    expect(overlaps, `overlapping map choices at ${width}px`).toBe(false)
  }
  await page.setViewportSize(size)
  const friends = page.getByRole('radio', { name: 'Friends' })
  await friends.focus()
  await page.keyboard.press('ArrowRight')
  await expect(page.getByRole('radio', { name: 'Teammates' })).toBeChecked()
  await expect(page.getByText('An example at the Gym')).toBeVisible()
  await page.getByRole('radio', { name: 'Outings' }).click()
  await expect(page.getByText('An example at the Beach')).toBeVisible()
})

test('the example discovery follows the chosen interest and resets its conversation starter', async ({ page }) => {
  await page.goto('/')
  const discovery = page.getByRole('region', { name: 'Example discovery' })
  const show = discovery.getByRole('button', { name: 'See a conversation starter' })
  const hide = discovery.getByRole('button', { name: 'Hide conversation starter' })
  const starter = discovery.getByRole('blockquote').filter({ hasText: /\?/ })
  await page.getByRole('link', { name: 'See what your agent found' }).click()
  await expect(discovery).toBeInViewport()
  await expect(discovery).toContainText(/Sunday/i)
  await expect(discovery).toContainText(/café/i)
  await expect(show).toHaveAttribute('aria-expanded', 'false')
  await expect(starter).toBeHidden()

  await show.press('Enter')
  await expect(hide).toHaveAttribute('aria-expanded', 'true')
  await expect(starter).toBeVisible()
  await expectAccessible(page)
  await page.setViewportSize({ width: 320, height: 740 })
  await expectNoSidewaysScroll(page)
  await hide.press('Space')
  await expect(starter).toBeHidden()
  await show.click()
  await expect(starter).toBeVisible()

  await page.getByRole('radio', { name: 'Teammates' }).check()
  await expect(discovery).toContainText(/football|five-a-side/i)
  await expect(discovery).not.toContainText(/café/i)
  await expect(show).toHaveAttribute('aria-expanded', 'false')
  await expect(starter).toBeHidden()
  await expectNoSidewaysScroll(page)
})

test('signing up needs only the keyboard', async ({ page }) => {
  await page.goto('/')
  const reach = async (name: string | RegExp, role: 'link' | 'button' | 'textbox') => {
    for (let i = 0; i < 25; i++) {
      await page.keyboard.press('Tab')
      const target = page.getByRole(role, { name }).filter({ visible: true }).first()
      if (await target.evaluate((element) => element === document.activeElement)) {
        const outline = await target.evaluate((element) => getComputedStyle(element).outlineStyle + getComputedStyle(element).boxShadow)
        expect(outline).not.toBe('nonenone')
        return
      }
    }
    throw new Error(`Tab never reached ${name}`)
  }
  await reach('Create your account', 'link')
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(/\/sign-up$/)
  await reach('Email', 'textbox')
  await page.keyboard.type('sam@')
  await page.keyboard.press('Enter')
  await expect(page.getByText('That address is not complete')).toBeVisible()
})

test('a sheet holds focus, and Escape, Back and the close button all close it', async ({ page }) => {
  await page.goto('/kitchen-sink')
  const opener = page.getByRole('button', { name: 'Open sheet' })
  const sheet = page.getByRole('dialog', { name: 'The Library' })
  await opener.click()
  await expect(sheet).toBeVisible()
  for (let i = 0; i < 8; i++) {
    await page.keyboard.press('Tab')
    expect(await page.evaluate(() => document.activeElement === document.body || Boolean(document.activeElement?.closest('dialog')))).toBe(true)
  }
  await page.keyboard.press('Escape')
  await expect(sheet).toBeHidden()
  await expect(opener).toBeFocused()
  await opener.click()
  await page.goBack()
  await expect(sheet).toBeHidden()
  await expect(page).toHaveURL(/\/kitchen-sink$/)
  await opener.click()
  await sheet.getByRole('button', { name: 'Close', exact: true }).click()
  await expect(sheet).toBeHidden()
  // The extra history entry is removed just after closing. Then Back leaves the page.
  await page.waitForFunction(() => !(history.state as { alterDialog?: string } | null)?.alterDialog)
  await page.goto('/terms')
  await page.goBack()
  await expect(page).toHaveURL(/\/kitchen-sink$/)
})

test('losing the connection shows the offline page', async ({ page, context }) => {
  await page.goto('/')
  await page.evaluate(() => navigator.serviceWorker.ready)
  await page.reload()
  await context.setOffline(true)
  await page.goto('/sign-in').catch(() => undefined)
  await expect(page.getByRole('heading', { name: 'You are offline' })).toBeVisible()
  await context.setOffline(false)
})

test('configuration and headers are safe', async ({ request }) => {
  const config = (await (await request.get('/config.json')).json()) as object
  expect(Object.keys(config).sort()).toEqual(['auth_anon_key', 'auth_url', 'billing_enabled', 'email_enabled', 'environment', 'test_members'])
  const { 'content-security-policy': policy = '', ...headers } = (await request.get('/')).headers()
  expect(policy).toMatch(/script-src 'self' 'nonce-[^']+' 'strict-dynamic';/)
  expect(policy).toContain("frame-ancestors 'none'")
  expect(headers['x-content-type-options']).toContain('nosniff')
  expect(headers['x-powered-by']).toBeUndefined()
})

test('the selected agent and the sign-up guide fit on a narrow phone', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 740 })
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await page.goto('/')
  await expect(page.getByRole('main')).not.toContainText(/\b(?:tennis|dating)\b/i)
  // Allow for fractional CSS pixels reported by IntersectionObserver.
  const visible = { ratio: 0.99999 }
  const selected = page.locator('[data-avatar]:has(input:checked) img')
  await page.getByRole('button', { name: 'Next agent' }).scrollIntoViewIfNeeded()
  const choices = page.locator('[data-avatar] input')
  for (const choice of [choices.first(), choices.last()]) {
    await choice.check()
    await expect(selected).toBeInViewport(visible)
  }
  await page.getByRole('link', { name: 'Create your account' }).first().click()
  await expect(page.getByText(/Hi, I’m Pip/)).toBeVisible()
  await expect(page.getByRole('main').locator('img').first()).toBeInViewport(visible)
})
