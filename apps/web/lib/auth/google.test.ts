import { webcrypto } from 'node:crypto'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { publicConfig } from '../config'
import { authClient, sessionKey } from './client'
import { finishGoogleSignIn, googleSignInUrl } from './google'

const config = publicConfig({ PUBLIC_AUTH_URL: 'https://project.supabase.co', PUBLIC_AUTH_ANON_KEY: 'sb_publishable_test_fixture' })
const callback = window.location.origin + '/auth/confirm?flow=google'
const calls: string[] = []
let enabled = true
let proofStatus = 204

beforeEach(() => {
  enabled = true
  proofStatus = 204
  calls.length = 0
  vi.stubGlobal('crypto', webcrypto)
  vi.stubGlobal('fetch', async (input: string | Request, init?: RequestInit) => {
    if (input === '/config.json') return Response.json(config)
    if (input === '/v1/auth/verify') {
      expect(init?.method).toBe('POST')
      expect(new Headers(init?.headers).get('Authorization')).toMatch(/^Bearer /)
      expect(JSON.parse(String(init?.body))).toEqual({ token: 'widget-response' })
      calls.push(input)
      return new Response(null, { status: proofStatus })
    }
    const req = new Request(input, init)
    const url = new URL(req.url)
    expect(url.origin).toBe(config.auth_url)
    expect(req.headers.get('apikey')).toBe(config.auth_anon_key)
    calls.push(url.pathname + url.search)
    if (url.pathname === '/auth/v1/settings') return Response.json({ external: { google: enabled } })
    if (url.pathname === '/auth/v1/user') return Response.json({ id: 'fixture' })
    if (url.pathname === '/auth/v1/token') {
      const body = await req.json()
      expect(body.auth_code).toBe('single-use')
      expect(body.code_verifier).toBeTruthy()
      const encode = (value: object) => Buffer.from(JSON.stringify(value)).toString('base64url')
      return Response.json({
        access_token: [encode({ alg: 'HS256' }), encode({ exp: Date.now() / 1000 + 3600 }), 'YWJj'].join('.'),
        refresh_token: 'synthetic-refresh', provider_token: 'google-only', token_type: 'bearer', expires_in: 3600,
        user: { id: 'fixture' },
      })
    }
    throw new Error('Unexpected Auth request')
  })
})

afterEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  vi.unstubAllGlobals()
})

it('keeps an unavailable Google provider on the account screen', async () => {
  enabled = false
  expect(await googleSignInUrl('/world')).toBeNull()
  expect(sessionStorage.length).toBe(0)
})

it('rejects unsolicited, cancelled and replayed callbacks', async () => {
  expect(await finishGoogleSignIn(new URL(callback + '&code=single-use'))).toBeNull()
  await googleSignInUrl('/world')
  expect(await finishGoogleSignIn(new URL(callback + '#error=access_denied'))).toBeNull()
  expect(await finishGoogleSignIn(new URL(callback + '&code=single-use'))).toBeNull()
  expect(calls).toEqual(['/auth/v1/settings'])
})

it('never stores an unverified session when the managed check fails', async () => {
  await googleSignInUrl('/world')
  proofStatus = 403
  expect(await finishGoogleSignIn(new URL(callback + '&code=single-use'), 'widget-response')).toBeNull()
  expect(calls.at(-1)).toBe('/v1/auth/verify')
  expect(localStorage.getItem(sessionKey(config.auth_url))).toBeNull()
})

it('exchanges a Google code with PKCE, then establishes the ordinary project session', async () => {
  const url = new URL((await googleSignInUrl('/discoveries?view=chats'))!)
  expect(url.origin + url.pathname).toBe(config.auth_url + '/auth/v1/authorize')
  expect(url.searchParams.get('provider')).toBe('google')
  expect(url.searchParams.get('redirect_to')).toBe(callback)
  expect(url.searchParams.get('code_challenge_method')).toBe('s256')
  expect(url.searchParams.get('code_challenge')).toBeTruthy()
  expect(url.href).not.toContain('discoveries')
  const response = new URL(callback + '&code=single-use&next=https://other.invalid')
  expect(await finishGoogleSignIn(response, 'widget-response')).toBe('/discoveries?view=chats')
  expect(await finishGoogleSignIn(response)).toBeNull()
  expect(calls).toEqual(['/auth/v1/settings', '/auth/v1/token?grant_type=pkce', '/v1/auth/verify', '/auth/v1/user'])
  const kept = JSON.parse(localStorage.getItem(sessionKey(config.auth_url))!)
  expect(kept.user.id).toBe('fixture')
  expect(kept.provider_token).toBeUndefined()
  expect(sessionStorage.getItem(sessionKey(config.auth_url) + ':google')).toBeNull()
  await (await authClient()).auth.dispose()
})
