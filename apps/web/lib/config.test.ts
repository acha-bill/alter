import { afterEach, describe, expect, it, vi } from 'vitest'
import { GET } from '@/app/config.json/route'
import { publicConfig } from './config'
import { contentSecurityPolicy } from './csp'

const hosted = { PUBLIC_AUTH_URL: 'https://project.supabase.co', PUBLIC_AUTH_ANON_KEY: 'sb_publishable_test_fixture' }
const legacy = (role: string) => `eyJhbGciOiJIUzI1NiJ9.${btoa(JSON.stringify({ role })).replace(/=+$/, '')}.fixture`

afterEach(() => vi.unstubAllEnvs())

describe('public config', () => {
  it('publishes only the listed values', () => {
    const config = publicConfig({ APP_ENV: 'development', TEST_MEMBERS: 'true', JWT_SECRET: 'hidden', DATABASE_URL: 'hidden' })
    expect(JSON.stringify(config)).not.toContain('hidden')
    expect(config).toMatchObject({ environment: 'development', test_members: true, billing_enabled: false, auth_url: '' })
  })
  it('distinguishes in-app-only notifications from email delivery', () => {
    expect(publicConfig(hosted).email_enabled).toBe(true)
    expect(publicConfig({ ...hosted, EMAIL_DELIVERY: 'off' }).email_enabled).toBe(false)
  })
  it('treats an unknown environment as production and hides test members there', () => {
    expect(publicConfig({ ...hosted, APP_ENV: 'prod', TEST_MEMBERS: 'true' })).toMatchObject({ environment: 'production', test_members: false })
  })
  it('allows a hosted origin and a modern or legacy public key', () => {
    for (const key of [hosted.PUBLIC_AUTH_ANON_KEY, legacy('anon')]) {
      expect(publicConfig({ PUBLIC_AUTH_URL: hosted.PUBLIC_AUTH_URL + '/', PUBLIC_AUTH_ANON_KEY: key }))
        .toMatchObject({ auth_url: hosted.PUBLIC_AUTH_URL, auth_anon_key: key })
    }
  })
  it('requires a real Auth origin outside local development', () => {
    for (const url of ['', 'invalid', 'http://project.supabase.co', 'https://example.org/auth/v1', 'https://user:password@example.org']) {
      expect(() => publicConfig({ ...hosted, PUBLIC_AUTH_URL: url })).toThrow('PUBLIC_AUTH_URL')
    }
  })
  it('does not return private or invalid credentials from the config route', async () => {
    vi.stubEnv('APP_ENV', 'development')
    vi.stubEnv('PUBLIC_AUTH_URL', hosted.PUBLIC_AUTH_URL)
    for (const key of ['', 'sb_secret_private', 'invalid', 'invalid.invalid.invalid', legacy('service_role'), legacy('authenticated')]) {
      vi.stubEnv('PUBLIC_AUTH_ANON_KEY', key)
      const response = GET()
      expect(response.status).toBe(503)
      expect(await response.json()).toEqual({ error: 'Sign-in is not configured.' })
    }
  })
})

describe('content security policy', () => {
  const base = { nonce: 'n', secure: false, host: 'localhost:8088' }
  it('never allows inline or evaluated scripts', () => {
    const scripts = contentSecurityPolicy(base).split('; ').find((part) => part.startsWith('script-src'))
    expect(scripts).toBe("script-src 'self' 'nonce-n' 'strict-dynamic'")
  })
  it('allows the gateway socket and a hosted auth origin', () => {
    const policy = contentSecurityPolicy({ ...base, secure: true, host: 'alter.example', authUrl: 'https://abc.supabase.co/x' })
    expect(policy).toContain('wss://alter.example https://abc.supabase.co')
    expect(policy).toContain('upgrade-insecure-requests')
  })
  it('only permits the challenge frame when enabled', () => {
    expect(contentSecurityPolicy(base)).toContain("frame-src 'none'")
    expect(contentSecurityPolicy({ ...base, turnstile: true })).toContain('frame-src https://challenges.cloudflare.com')
  })
  it('ignores a forged host', () => expect(contentSecurityPolicy({ ...base, host: "x; script-src *" })).not.toContain('script-src *'))
})
