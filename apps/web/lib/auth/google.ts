import { AuthClient } from '@supabase/supabase-js'
import { loadConfig, type PublicConfig } from '@/lib/config'
import { authClient, sessionKey } from './client'
import { safePath } from './link'

const providerUrl = (config: PublicConfig) => (config.auth_url || window.location.origin) + '/auth/v1'
const flowKey = (config: PublicConfig) => sessionKey(config.auth_url) + ':google'

// Only this tab needs the PKCE verifier. Let the SDK manage the temporary
// keys, keeping the returned Google credentials out of persistent storage.
function googleClient(config: PublicConfig) {
  const key = flowKey(config)
  return new AuthClient({
    url: providerUrl(config),
    headers: { apikey: config.auth_anon_key },
    storageKey: key,
    storage: {
      getItem: name => sessionStorage.getItem(name),
      setItem: (name, value) => { if (name !== key) sessionStorage.setItem(name, value) },
      removeItem: name => sessionStorage.removeItem(name),
    },
    flowType: 'pkce',
    autoRefreshToken: false,
    detectSessionInUrl: false,
    skipAutoInitialize: true,
  })
}

/** A disabled provider would otherwise strand the member on an API error page. */
export async function googleSignInUrl(next: string): Promise<string | null> {
  const config = await loadConfig()
  const settings = await fetch(providerUrl(config) + '/settings', {
    headers: { apikey: config.auth_anon_key }, cache: 'no-store', signal: AbortSignal.timeout(10000),
  })
  if (!settings.ok) throw new Error('Could not check sign-in options')
  if ((await settings.json()).external?.google !== true) return null

  const client = googleClient(config)
  try {
    const { data, error } = await client.signInWithOAuth({
      provider: 'google',
      options: { redirectTo: window.location.origin + '/auth/confirm?flow=google', skipBrowserRedirect: true },
    })
    if (error) throw error
    sessionStorage.setItem(flowKey(config) + ':next', safePath(next))
    return data.url
  } finally {
    await client.dispose()
  }
}

/** Only complete a flow started in this tab. The destination never travels to Google. */
export async function finishGoogleSignIn(url: URL, proof?: string): Promise<string | null> {
  const config = await loadConfig()
  const key = flowKey(config)
  const next = sessionStorage.getItem(key + ':next')
  sessionStorage.removeItem(key + ':next')
  const code = url.searchParams.get('code')
  const fragment = new URLSearchParams(url.hash.slice(1))
  if (!next || !code || url.searchParams.has('error') || fragment.has('error')) return null

  const client = googleClient(config)
  try {
    const { data, error } = await client.exchangeCodeForSession(code)
    if (error) return null
    // Use the same app session and auth state listeners as email sign-in.
    const { access_token, refresh_token } = data.session
    // Do not persist or announce a session until the API has verified it.
    if (proof !== undefined) {
      const check = await fetch('/v1/auth/verify', {
        method: 'POST',
        headers: { Authorization: 'Bearer ' + access_token, 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: proof }),
        redirect: 'error', cache: 'no-store', signal: AbortSignal.timeout(15000),
      })
      if (check.status !== 204) return null
    }
    const result = await (await authClient()).auth.setSession({ access_token, refresh_token })
    return result.error ? null : safePath(next)
  } finally {
    await client.dispose()
  }
}
