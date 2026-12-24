import { createClient, type Session, type SupabaseClient } from '@supabase/supabase-js'
import { loadConfig } from '@/lib/config'

let pending: Promise<SupabaseClient> | undefined

/** Keep the original local key. A different issuer must never receive its refresh token. */
export function sessionKey(authUrl: string) {
  return authUrl ? `alter.session:${new URL(authUrl).host}` : 'alter.session'
}

export async function clearStoredSession() {
  const config = await loadConfig()
  window.localStorage.removeItem(sessionKey(config.auth_url))
}

/**
 * Supabase is used for Auth only. Email links are handled by /auth/confirm, so the
 * client never reads the URL by itself. The implicit flow lets someone register on a
 * laptop and open the link on their phone; its tokens travel in the URL fragment,
 * which browsers never send to a server, and are removed from the address bar at once.
 */
export function authClient(): Promise<SupabaseClient> {
  pending ??= loadConfig()
    .then((config) =>
      createClient(config.auth_url || window.location.origin, config.auth_anon_key, {
        auth: {
          flowType: 'implicit',
          detectSessionInUrl: false,
          persistSession: true,
          autoRefreshToken: true,
          storageKey: sessionKey(config.auth_url),
        },
      }),
    )
    .catch((error: unknown) => {
      pending = undefined
      throw error
    })
  return pending
}

/** A valid access token, refreshed first when it is about to expire. Null when signed out. */
export async function accessToken(): Promise<string | null> {
  const client = await authClient()
  const { data } = await client.auth.getSession()
  return data.session?.access_token ?? null
}

let refreshing: Promise<string | null> | undefined

/** Forces one refresh, shared by every caller that hit a 401 at the same moment. */
export function refreshAccessToken(): Promise<string | null> {
  refreshing ??= authClient()
    .then((client) => client.auth.refreshSession())
    .then(({ data }: { data: { session: Session | null } }) => data.session?.access_token ?? null)
    .finally(() => {
      refreshing = undefined
    })
  return refreshing
}
