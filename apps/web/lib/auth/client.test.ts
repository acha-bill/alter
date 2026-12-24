import { afterEach, expect, it, vi } from 'vitest'
import { publicConfig } from '../config'
import { authClient, clearStoredSession, sessionKey } from './client'

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.clear()
})

it('keeps existing local sessions and separates Supabase project hosts', () => {
  expect(sessionKey('')).toBe('alter.session')
  expect(sessionKey('https://alpha.supabase.co')).not.toBe(sessionKey('https://beta.supabase.co'))
  expect(sessionKey('https://alpha.supabase.co')).not.toBe(sessionKey(''))
})

it('uses the hosted Auth origin and publishable key without reading or clearing another session', async () => {
  const config = publicConfig({
    APP_ENV: 'development',
    PUBLIC_AUTH_URL: 'https://alpha.supabase.co',
    PUBLIC_AUTH_ANON_KEY: 'sb_publishable_test_fixture',
  })
  const keys = [sessionKey(''), sessionKey('https://beta.supabase.co')]
  for (const key of keys) localStorage.setItem(key, 'existing')
  const requests: { url: string; apiKey: string | null }[] = []
  vi.stubGlobal('fetch', async (input: string | Request, init?: RequestInit) => {
    if (input === '/config.json') return Response.json(config)
    const request = new Request(input, init)
    requests.push({ url: request.url, apiKey: request.headers.get('apikey') })
    return Response.json({
      access_token: 'synthetic-access', refresh_token: 'synthetic-refresh',
      token_type: 'bearer', expires_in: 3600, user: { id: 'synthetic' },
    })
  })
  const client = await authClient()
  try {
    const { error } = await client.auth.signInWithPassword({ email: 'synthetic@example.invalid', password: 'synthetic' })
    expect(error).toBeNull()
    expect(requests).toEqual([{ url: config.auth_url + '/auth/v1/token?grant_type=password', apiKey: config.auth_anon_key }])
    const active = sessionKey(config.auth_url)
    expect(localStorage.getItem(active)).not.toBeNull()
    await clearStoredSession()
    expect(localStorage.getItem(active)).toBeNull()
    for (const key of keys) expect(localStorage.getItem(key)).toBe('existing')
  } finally {
    await client.auth.dispose()
  }
})
