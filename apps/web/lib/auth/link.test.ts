import { describe, expect, it } from 'vitest'
import { parseEmailLink, safePath } from './link'

const parse = (rest: string) => parseEmailLink(new URL(`http://alter.test/auth/confirm${rest}`))

describe('email links', () => {
  it('reads tokens from the fragment', () => {
    expect(parse('?flow=recovery#access_token=a&refresh_token=r&type=recovery')).toEqual({ type: 'session', kind: 'recovery', accessToken: 'a', refreshToken: 'r' })
  })
  it('reads a token hash from the query', () => {
    expect(parse('?token_hash=h&type=signup')).toEqual({ type: 'token', kind: 'signup', tokenHash: 'h', otp: 'signup' })
  })
  it('knows what an expired link was for', () => {
    expect(parse('?flow=recovery#error=access_denied&error_code=otp_expired')).toEqual({ type: 'failed', kind: 'recovery', expired: true })
  })
  it('notices when there is no link', () => expect(parse('')).toEqual({ type: 'none' }))
})

describe('safePath', () => {
  it.each([
    ['/chats/1?x=2', '/chats/1?x=2'],
    ['https://evil.test', '/world'],
    ['//evil.test', '/world'],
    ['/\\evil.test', '/world'],
    ['javascript:alert(1)', '/world'],
    [undefined, '/world'],
  ])('%s becomes %s', (input, expected) => expect(safePath(input)).toBe(expected))
})
