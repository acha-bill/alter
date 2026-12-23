import type { AuthError, EmailOtpType, SupabaseClient } from '@supabase/supabase-js'

export type LinkKind = 'signup' | 'recovery' | 'email_change'

export type EmailLink =
  | { type: 'token'; kind: LinkKind; tokenHash: string; otp: EmailOtpType }
  | { type: 'session'; kind: LinkKind; accessToken: string; refreshToken: string }
  | { type: 'failed'; kind: LinkKind; expired: boolean }
  /** Someone opened the page without a link. */
  | { type: 'none' }

const kindOf = (value: string | null): LinkKind =>
  value === 'recovery' ? 'recovery' : value === 'email_change' ? 'email_change' : 'signup'

/**
 * Understands both email link shapes: a token hash in the query, and the tokens or
 * error that Supabase puts in the fragment after its own verify page.
 */
export function parseEmailLink(url: URL): EmailLink {
  const query = url.searchParams
  const fragment = new URLSearchParams(url.hash.replace(/^#/, ''))
  const read = (name: string) => query.get(name) ?? fragment.get(name)
  // `flow` is ours: a failed link does not say what it was for.
  const kind = kindOf(read('type') ?? query.get('flow'))

  if (read('error') || read('error_code')) {
    return { type: 'failed', kind, expired: read('error_code') === 'otp_expired' }
  }
  const accessToken = fragment.get('access_token')
  const refreshToken = fragment.get('refresh_token')
  if (accessToken && refreshToken) return { type: 'session', kind, accessToken, refreshToken }
  const tokenHash = query.get('token_hash')
  if (tokenHash) return { type: 'token', kind, tokenHash, otp: (query.get('type') ?? 'signup') as EmailOtpType }
  return { type: 'none' }
}

export async function openEmailLink(
  client: SupabaseClient,
  link: Extract<EmailLink, { type: 'token' | 'session' }>,
): Promise<AuthError | null> {
  const { error } =
    link.type === 'token'
      ? await client.auth.verifyOtp({ token_hash: link.tokenHash, type: link.otp })
      : await client.auth.setSession({ access_token: link.accessToken, refresh_token: link.refreshToken })
  return error
}

/** Only ever returns a path on this site, so `next` cannot send anyone elsewhere. */
export function safePath(next: string | null | undefined, fallback = '/world'): string {
  if (!next || !next.startsWith('/')) return fallback
  try {
    const url = new URL(next, 'https://alter.invalid')
    return url.origin === 'https://alter.invalid' ? url.pathname + url.search + url.hash : fallback
  } catch {
    return fallback
  }
}
