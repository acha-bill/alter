// Launched by TestAccessAndWorld against its own migrated, disposable database.
import { chromium, expect } from '@playwright/test'
const browser = await chromium.launch()
try {
  const page = await browser.newPage()
  const failures = []
  page.setDefaultTimeout(5000)
  page.on('pageerror', error => failures.push(error.name))
  page.on('response', response => {
    if (response.status() >= 400) failures.push([response.status(), new URL(response.url()).pathname])
  })
  const base = process.argv[2]
  await page.goto(base)
  await expect(page.getByText('Total members')).toBeVisible()
  for (const [path, endpoint] of [
    ['members', 'members'], ['moderation', 'reports'], ['notifications', 'notifications'],
    ['health', 'health'], ['admins', 'admins'], ['audit', 'audit'], ['world', 'world'],
  ]) {
    const request = page.waitForResponse(response => new URL(response.url()).pathname === '/admin-api/' + endpoint)
    await page.goto(base + '/#/' + path)
    expect((await request).status()).toBe(200)
  }
  await page.getByLabel('Maximum residents').fill('6')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('World settings saved.')).toBeVisible()
  await page.getByText('Manage residents').click()
  const atlas = page.getByRole('article').filter({ hasText: 'Atlas' })
  await atlas.getByRole('button', { name: 'Pause', exact: true }).click()
  await expect(page.getByText('Atlas paused.')).toBeVisible()
  await page.reload()
  await expect(atlas.getByRole('button', { name: 'Resume', exact: true })).toBeVisible()
  await page.goto(base + '/#/audit')
  await page.locator('details.audit summary').first().click()
  await expect(page.getByText('Atlas', { exact: false }).first()).toBeVisible()
  expect(failures).toEqual([])
} finally {
  await browser.close()
}
