import { createHash } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll } from '../support/me'

test.use({ serviceWorkers: 'block', trace: 'off', screenshot: 'off' })

const project = 'https://alter-auth.supabase.test'
const publishable = 'sb_publishable_synthetic_test'
const user = {
  id: '00000000-0000-4000-8000-000000000001', email: 'sam@alter.test', aud: 'authenticated',
  app_metadata: { provider: 'google' }, user_metadata: {}, created_at: new Date(0).toISOString(),
}

// Only the browser and Supabase SDK are real. No Google credentials or outbound requests.
async function google(page: Page, baseURL: string, mode: 'new' | 'returning' | 'denied' | 'disabled') {
  const { origin: app, hostname } = new URL(baseURL)
  // Chromium treats the intercepted document as public. Let it load the local
  // development server’s scripts and live-reload socket on this origin only.
  if (['localhost', '127.0.0.1', '[::1]'].includes(hostname)) {
    await page.context().grantPermissions(['local-network-access'], { origin: app })
  }
  const exp = Math.floor(Date.now() / 1000) + 3600
  const payload = Buffer.from(JSON.stringify({ sub: user.id, exp })).toString('base64url')
  const token = `e30.${payload}.eA`
  const calls = { authorizations: 0, exchanges: 0, profiles: 0 }
  let challenge = ''
  await page.routeWebSocket('**/v1/realtime', socket => {
    socket.onMessage(() => socket.send(JSON.stringify({ type: 'ready', payload: {} })))
  })
  await page.route('**/*', async route => {
    const request = route.request()
    const url = new URL(request.url())
    const path = url.pathname
    if (url.origin === app) {
      if (path === '/config.json') return route.fulfill({ json: {
        auth_url: project, auth_anon_key: publishable, environment: 'development', email_enabled: false, billing_enabled: false, test_members: false,
      } })
      if (request.resourceType() === 'document') {
        // A real hosted build puts its project in connect-src. Mirror that for this fixture.
        const response = await route.fetch()
        const headers = response.headers()
        headers['content-security-policy'] = headers['content-security-policy']!.replace('connect-src ', `connect-src ${project} `)
        return route.fulfill({ response, headers })
      }
      if (path === '/v1/me') {
        expect(request.headers().authorization === `Bearer ${token}`).toBe(true)
        calls.profiles++
        return route.fulfill({ json: {
          id: user.id, email: user.email, email_verified: true, first_name: mode === 'new' ? '' : 'Sam', headline: '',
          area_label: '', languages: [], timezone: 'UTC', photo_url: null, discoverable: false, dating_opt_in: false,
          onboarding_step: mode === 'new' ? 'eligibility' : 'done', role: 'member', plan: 'free', test_member: false,
          unread: { discoveries: 0, chats: 0, notifications: 0, approvals: 0 },
        } })
      }
      if (path === '/v1/catalog') return route.fulfill({ json: { personalities: [], districts: [], avatars: [], categories: [] } })
      if (path === '/v1/world') return route.fulfill({ json: {
        agent: { id: 'agent', name: 'Pip', avatar_id: 'moss', accent: 'default', accessory: 'none', autonomy: 'balanced' },
        activity: { state: 'home', district: 'home', text: 'Pip is at home.' }, neighbours: [], last_seq: 0,
      } })
      if (path.startsWith('/v1/')) return route.fulfill({ json: { items: [] } })
      return route.continue()
    }
    if (url.origin !== project) return route.abort()
    const headers = { 'access-control-allow-origin': app }
    if (path === '/auth/v1/authorize') {
      calls.authorizations++
      expect(url.searchParams.get('provider')).toBe('google')
      expect(url.searchParams.get('code_challenge_method')?.toLowerCase()).toBe('s256')
      challenge = url.searchParams.get('code_challenge') ?? ''
      expect(challenge).toHaveLength(43)
      const callback = new URL(url.searchParams.get('redirect_to')!)
      expect(callback.origin).toBe(app)
      expect(callback.pathname).toBe('/auth/confirm')
      expect(callback.searchParams.get('flow')).toBe('google')
      expect(callback.searchParams.has('next')).toBe(false)
      if (mode === 'denied') callback.searchParams.set('error', 'access_denied')
      else callback.searchParams.set('code', 'synthetic-code')
      return route.fulfill({ contentType: 'text/html', body: `<a href="${callback.href}">Return to Say Hi For Me</a>` })
    }
    expect(request.headers().apikey).toBe(publishable)
    if (path === '/auth/v1/settings') return route.fulfill({ headers, json: { external: { google: mode !== 'disabled' } } })
    if (path === '/auth/v1/token') {
      calls.exchanges++
      expect(url.searchParams.get('grant_type')).toBe('pkce')
      const { auth_code, code_verifier } = request.postDataJSON()
      expect(auth_code).toBe('synthetic-code')
      expect(createHash('sha256').update(code_verifier).digest('base64url')).toBe(challenge)
      return route.fulfill({ headers, json: {
        access_token: token, refresh_token: 'synthetic-refresh', token_type: 'bearer', expires_in: 3600, user,
      } })
    }
    if (path === '/auth/v1/user') return route.fulfill({ headers, json: user })
    return route.abort()
  })
  return calls
}

const start = async (page: Page, path: string) => {
  const hydrated = page.waitForResponse(response => new URL(response.url()).pathname === '/config.json')
  await page.goto(path)
  await hydrated
  await expectNoSidewaysScroll(page)
  await page.getByRole('button', { name: 'Continue with Google' }).click()
}

for (const scenario of [
  { mode: 'new', from: '/sign-up', to: '/onboarding', title: 'new members begin onboarding' },
  { mode: 'returning', from: '/sign-in?next=%2Fsettings', to: '/settings', title: 'returning members resume a local page' },
  { mode: 'returning', from: '/sign-in?next=https%3A%2F%2Fother.test', to: '/world', title: 'an external next URL stays on Say Hi For Me' },
] as const) {
  test(`Google sign-in: ${scenario.title}`, async ({ page, baseURL }) => {
    const calls = await google(page, baseURL!, scenario.mode)
    await start(page, scenario.from)
    await page.getByRole('link', { name: 'Return to Say Hi For Me' }).click()
    await expect(page).toHaveURL(scenario.to)
    await expect.poll(() => calls.profiles).toBeGreaterThan(0)
    expect(calls.exchanges).toBe(1)
    if (scenario.mode === 'new') await expect(page.getByLabel('First name')).toBeVisible()
    if (scenario.to === '/settings') await expect(page.getByText(`Signed in as ${user.email}`)).toBeVisible()
    if (scenario.to === '/world') await expect(page.getByRole('region', { name: 'What Pip is doing' })).toBeVisible()
  })
}

test('declining Google sign-in clears the callback without opening an account', async ({ page, baseURL }) => {
  const calls = await google(page, baseURL!, 'denied')
  await start(page, '/sign-in')
  await page.getByRole('link', { name: 'Return to Say Hi For Me' }).click()
  await expect(page.getByRole('heading', { name: 'Google sign-in didn’t finish' })).toBeVisible()
  expect(page.url()).not.toContain('access_denied')
  expect(calls.exchanges + calls.profiles).toBe(0)
})

test('a Google callback without a sign-in started in this tab cannot create a session', async ({ page, baseURL }) => {
  const calls = await google(page, baseURL!, 'returning')
  await page.goto('/auth/confirm?flow=google&code=synthetic-code')
  await expect(page.getByRole('heading', { name: 'Google sign-in didn’t finish' })).toBeVisible()
  expect(page.url()).not.toContain('synthetic-code')
  expect(calls.exchanges + calls.profiles).toBe(0)
})

test('a disabled Google provider reports the error and respects the sign-in mode', async ({ page, baseURL }) => {
  const calls = await google(page, baseURL!, 'disabled')
  await start(page, '/sign-in')
  await expect(page.getByRole('main').getByRole('alert')).toContainText('Google sign-in is unavailable. Please try again later.')
  if (process.env.GOOGLE_ONLY === 'true') await expect(page.getByLabel('Email')).toHaveCount(0)
  else await expect(page.getByLabel('Email')).toBeEditable()
  expect(calls.authorizations).toBe(0)
})
