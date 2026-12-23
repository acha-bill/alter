import { describe, expect, it } from 'vitest'
import { publicConfig } from './config'
import { contentSecurityPolicy } from './csp'

describe('public config', () => {
  it('publishes only the listed values', () => {
    const config = publicConfig({ APP_ENV: 'development', TEST_MEMBERS: 'true', JWT_SECRET: 'hidden', DATABASE_URL: 'hidden' })
    expect(JSON.stringify(config)).not.toContain('hidden')
    expect(config).toMatchObject({ environment: 'development', test_members: true, billing_enabled: false, auth_url: '' })
  })
  it('treats an unknown environment as production and hides test members there', () => {
    expect(publicConfig({ APP_ENV: 'prod', TEST_MEMBERS: 'true' })).toMatchObject({ environment: 'production', test_members: false })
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
  it('ignores a forged host', () => expect(contentSecurityPolicy({ ...base, host: "x; script-src *" })).not.toContain('script-src *'))
})
