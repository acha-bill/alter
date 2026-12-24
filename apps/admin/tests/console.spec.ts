import { test, expect, type Page } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { defaults, newResident } from '../src/population'

async function serveFixtures(page: Page) {
  const now = new Date().toISOString()
  const me = {
    id: 'test-admin',
    name: 'Example Admin',
    email: 'admin@example.test',
    csrf: 'synthetic',
    expires_at: new Date(Date.now() + 3_600_000).toISOString(),
  }
  const member = {
    id: 'member',
    name: 'Test Member',
    email: 'member@example.test',
    role: 'member',
    status: 'active',
    created_at: now,
    verified: true,
    onboarded: true,
    agent_name: 'Moss',
    agent_paused: false,
    last_seen_at: now,
    active_intents: 1,
    connections: 3,
    introductions: 9,
    plan: 'free',
  }
  const metrics = {
    registrations: 27,
    active_members: 82,
    onboarded: 23,
    discoveries: 213,
    introductions: 57,
    connections: 22,
    conversations: 20,
    meaningful: 12,
    ai_cost_usd: 8.46,
    emails_sent: 88,
    emails_failed: 0,
  }
  const options = {
    avatars: ['moss', 'cairn'],
    accents: ['moss-woodland'],
    accessories: ['moss-satchel'],
    districts: [
      { id: 'park', name: 'Park' },
      { id: 'trail', name: 'Trail' },
    ],
  }
  const world = {
    revision: 1,
    settings: defaults,
    residents: [{ ...newResident(options), id: 'one', name: 'Example', districts: ['park'] }],
    options,
  }
  const report = {
    id: 'r',
    reason: 'spam',
    subject_kind: 'member',
    subject_id: 'member',
    subject_name: 'Test Member',
    state: 'open',
    created_at: now,
    history: [],
  }
  const jobs = [{ id: '3', kind: 'welcome_email', attempts: 5, retryable: true, failed_at: now }]
  const responses: Record<string, unknown> = {
    session: me,
    overview: {
      members: 312,
      active_intents: 193,
      open_reports: 2,
      failed_jobs: 1,
      current: metrics,
      previous: { ...metrics, registrations: 20, active_members: 77, connections: 19 },
    },
    members: { items: [member], limit: 30, total: 1, offset: 0 },
    'members/member': member,
    reports: { items: [report], limit: 30, total: 1, offset: 0 },
    admins: { items: [{ ...me, granted_at: now }] },
    audit: {
      items: [
        {
          id: 'example-audit-id',
          actor: me.email,
          action: 'resident.created',
          target: 'one',
          created_at: now,
          details: { revision: 1 },
        },
      ],
      total: 1,
      page: 1,
    },
    health: {
      database: true,
      worker: true,
      api: null,
      version: 'demo',
      checked_at: now,
      queued_jobs: 0,
      running_jobs: 0,
      failed_jobs: 1,
      checks: [{ name: 'Queue', status: 'healthy', detail: 'Available' }],
      jobs,
    },
    notifications: {
      notifications: 20,
      push_devices: 3,
      push_processed: 3,
      emails_sent: 14,
      emails_failed: 2,
      emails_queued: 0,
      emails_suppressed: 0,
      welcome_completed: 8,
      welcome_failed: 1,
      jobs,
      templates: [{ name: 'welcome', subject: 'Sample preview', html: '<h1>Example</h1>' }],
    },
    world,
  }
  const writes: { path: string; body: Record<string, unknown> }[] = []
  await page.route('**/admin-api/**', async (route) => {
    const req = route.request()
    const path = new URL(req.url()).pathname.slice('/admin-api/'.length)
    if (req.method() === 'GET') return route.fulfill({ json: responses[path] ?? {} })
    expect(req.headers()['x-csrf-token']).toBe('synthetic')
    const body = req.postDataJSON()
    writes.push({ path, body })
    if (path === 'notifications/preview') return route.fulfill({ json: { token: 'previewed', count: 21 } })
    if (path === 'members/member/actions') member.status = 'suspended'
    if (path === 'world' || path.startsWith('residents')) {
      expect(body.revision).toBe(world.revision++)
      if (path === 'world') world.settings = body.settings
      else if (req.method() === 'POST') world.residents.push({ ...body.resident, id: 'two' })
      else if (req.method() === 'DELETE')
        world.residents = world.residents.filter((r) => 'residents/' + r.id !== path)
      else
        world.residents = world.residents.map((r) =>
          'residents/' + r.id === path ? { ...body.resident, id: r.id } : r,
        )
      return route.fulfill({ json: world })
    }
    return route.fulfill({ json: { ok: true } })
  })
  return writes
}

async function visit(page: Page, title: string) {
  const menu = page.getByRole('button', { name: 'Open navigation' })
  if (await menu.isVisible()) await menu.click()
  await page.getByRole('navigation').getByRole('link', { name: title, exact: true }).click()
  await expect(page.getByRole('heading', { name: title, exact: true, level: 1 })).toBeVisible()
}
test('all sections work at this viewport with no serious accessibility violations', async ({ page }, info) => {
  await serveFixtures(page)
  await page.goto('/')
  await expect(page.getByText('312')).toBeVisible()
  const errors: string[] = []
  page.on('pageerror', (error) => errors.push(error.name))
  for (const [title, content] of [
    ['Overview', 'Total members'],
    ['Members', 'Test Member'],
    ['Moderation', 'Spam'],
    ['Notifications', 'Email previews'],
    ['World', 'Preview'],
    ['Residents', 'Example'],
    ['System health', 'Queue'],
    ['Administrators', 'Access list'],
    ['Audit log', 'Resident created'],
  ]) {
    await visit(page, title)
    await expect(page.getByText(content, { exact: true }).first()).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), title).toBe(true)
    if (process.env.ADMIN_TEST_SCREENSHOTS && ['Overview', 'World', 'Residents'].includes(title))
      await page.screenshot({ path: '/tmp/admin-demo-' + info.project.name + title + '.png', fullPage: true })
    const results = await new AxeBuilder({ page }).analyze()
    expect
      .soft(
        results.violations
          .filter((v) => ['critical', 'serious'].includes(v.impact || ''))
          .map((v) => [v.id, v.nodes.map((n) => n.target)]),
        title,
      )
      .toEqual([])
  }
  expect(errors).toEqual([])
})
test('member actions require a reason', async ({ page }) => {
  const writes = await serveFixtures(page)
  await page.goto('/#/members')
  await page.getByText('Test Member').click()
  await page.getByRole('button', { name: 'Suspend account' }).click()
  const dialog = page.getByRole('dialog', { name: 'Suspend account' })
  const confirm = dialog.getByRole('button', { name: 'Suspend account' })
  await expect(confirm).toBeDisabled()
  await dialog.getByRole('textbox').fill('Test reason')
  await confirm.click()
  await expect(page.getByRole('button', { name: 'Restore account' })).toBeVisible()
  expect(writes).toEqual([{ path: 'members/member/actions', body: { action: 'suspend', reason: 'Test reason' } }])
})
test('announcement review and typed confirmation are mandatory', async ({ page }) => {
  const writes = await serveFixtures(page)
  await page.goto('/#/notifications')
  await page.getByText('Sample preview').click()
  await expect(page.locator('iframe')).toHaveAttribute('sandbox', '')
  await page.getByRole('button', { name: 'Close', exact: true }).click()
  await page.getByRole('button', { name: 'New announcement' }).click()
  await page.getByLabel('Title', { exact: true }).fill('Example')
  await page.getByLabel(/^Message/).fill('Synthetic test')
  await page.getByRole('button', { name: 'Review audience' }).click()
  const send = page.getByRole('button', { name: 'Send announcement' })
  await expect(send).toBeDisabled()
  expect(writes.map((w) => w.path)).toEqual(['notifications/preview'])
  await page.getByLabel(/^Type SEND/).fill('SEND')
  await send.click()
  await expect(page.getByText('Announcement accepted for delivery.')).toBeVisible()
  expect(writes[1].body).toMatchObject({ token: 'previewed', confirm: 'SEND' })
})
test('world settings and resident changes send current revisions', async ({ page }) => {
  const writes = await serveFixtures(page)
  await page.goto('/#/world')
  await page.getByLabel('Maximum residents').fill('6')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByText('World settings saved.')).toBeVisible()
  await page.getByText('Manage residents').click()
  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  await expect(page.getByText('Example paused.')).toBeVisible()
  await page.getByRole('button', { name: 'Create resident' }).click()
  const modal = page.getByRole('dialog')
  await modal.getByLabel('Name', { exact: true }).fill('Sample')
  await modal.getByRole('group', { name: 'Preferred places', exact: true }).getByText('Trail').click()
  await modal.getByRole('button', { name: 'Create resident' }).click()
  await expect(page.getByText('Resident created.')).toBeVisible()
  await page.getByRole('article').filter({ hasText: 'Sample' }).getByRole('button', { name: 'Edit' }).click()
  await modal.getByLabel('Name', { exact: true }).fill('Sample Two')
  await modal.getByRole('button', { name: 'Save resident' }).click()
  await page.getByRole('button', { name: 'Delete Sample Two' }).click()
  await modal.getByRole('button', { name: 'Delete resident' }).click()
  await expect(page.getByText('Resident removed.')).toBeVisible()
  expect(writes.map((w) => w.path)).toEqual([
    'world',
    'residents/one',
    'residents',
    'residents/two',
    'residents/two',
  ])
})
test('an expired session hides admin pages', async ({ page }) => {
  await page.route('**/admin-api/session', (route) => route.fulfill({ status: 401, json: { error: 'expired' } }))
  await page.goto('/')
  await expect(page.getByRole('link', { name: /Sign in/ })).toHaveAttribute('href', /^\/cdn-cgi\/access\/logout/)
  await expect(page.getByRole('navigation')).toHaveCount(0)
})
test('sensitive retries ask for a fresh sign-in after the access window closes', async ({ page }) => {
  await serveFixtures(page)
  await page.route('**/admin-api/jobs/3/retry', (route) =>
    route.fulfill({ status: 428, json: { error: 'sign in again' } }),
  )
  await page.goto('/#/health')
  await page.getByRole('button', { name: 'Retry', exact: true }).click()
  await page.getByRole('textbox').fill('Synthetic check')
  await page.getByRole('button', { name: 'Retry job' }).click()
  await expect(page.getByRole('link', { name: 'Sign in again' })).toHaveAttribute(
    'href',
    /^\/cdn-cgi\/access\/logout/,
  )
  await expect(page.getByText('Job queued for another attempt.')).toHaveCount(0)
})
test('reports and administrator grants use distinct audit fields', async ({ page }) => {
  const writes = await serveFixtures(page)
  await page.goto('/#/moderation')
  await page.getByText('Spam').click()
  await page.getByRole('button', { name: 'Start review' }).click()
  const dialog = page.getByRole('dialog', { name: 'Start review' })
  await dialog.getByRole('textbox').fill('Example note')
  await dialog.getByRole('button', { name: 'Start review' }).click()
  await expect(dialog).toHaveCount(0)
  await page.getByRole('button', { name: 'Close', exact: true }).click()
  await visit(page, 'Administrators')
  await page.getByRole('button', { name: 'Add administrator' }).click()
  await page.getByRole('searchbox').fill('Member')
  await page.getByRole('button', { name: 'Search' }).click()
  await page.getByText('Test Member').click()
  await page.getByRole('textbox').fill('Example reason')
  await page.getByRole('button', { name: 'Grant admin access' }).click()
  await expect(page.getByText('Change saved.')).toBeVisible()
  expect(writes).toEqual([
    { path: 'reports/r/actions', body: { action: 'review', note: 'Example note' } },
    { path: 'admins', body: { profile_id: 'member', reason: 'Example reason' } },
  ])
})
