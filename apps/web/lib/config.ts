/** Everything the browser may know about its environment. Never add a secret here. */
export type PublicConfig = {
  /** Origin that serves `/auth/v1`. Empty means this origin, through the gateway. */
  auth_url: string
  /** Supabase publishable key. Public by design. */
  auth_anon_key: string
  email_enabled: boolean
  billing_enabled: boolean
  test_members: boolean
  environment: 'development' | 'staging' | 'production'
}

type Env = Record<string, string | undefined>

export function appEnvironment(env: Env): PublicConfig['environment'] {
  return env.APP_ENV === 'development' || env.APP_ENV === 'staging' ? env.APP_ENV : 'production'
}

// Only a publishable key or the old anon role belongs in a browser. This
// checks the key type to prevent disclosure. Supabase authenticates it.
function isPublicKey(key: string) {
  if (/^sb_publishable_[a-zA-Z0-9_-]+$/.test(key)) return true
  const jwt = /^[A-Za-z0-9_-]+\.([A-Za-z0-9_-]+)\.[A-Za-z0-9_-]+$/.exec(key)
  if (!jwt) return false
  try {
    return JSON.parse(atob(jwt[1]!.replace(/-/g, '+').replace(/_/g, '/')))?.role === 'anon'
  } catch {
    return false
  }
}

export function publicConfig(env: Env): PublicConfig {
  const environment = appEnvironment(env)
  const authUrl = env.PUBLIC_AUTH_URL?.trim().replace(/\/+$/, '') ?? ''
  const key = env.PUBLIC_AUTH_ANON_KEY?.trim() ?? ''
  if (authUrl || environment !== 'development') {
    const url = URL.parse(authUrl)
    if (!url || url.protocol !== 'https:' || url.origin !== authUrl) throw new Error('Invalid PUBLIC_AUTH_URL')
    if (!isPublicKey(key)) throw new Error('Invalid PUBLIC_AUTH_ANON_KEY')
  }
  return {
    auth_url: authUrl,
    // The local auth server ignores this key, but the Supabase client insists on one.
    auth_anon_key: authUrl ? key : 'local-development',
    email_enabled: env.EMAIL_DELIVERY !== 'off',
    billing_enabled: env.BILLING_ENABLED === 'true',
    test_members: environment !== 'production' && env.TEST_MEMBERS === 'true',
    environment,
  }
}

let pending: Promise<PublicConfig> | undefined

/** Reads /config.json once per page load. A failed read is retried on the next call. */
export function loadConfig(): Promise<PublicConfig> {
  pending ??= fetch('/config.json', { cache: 'no-store' })
    .then((response) => {
      if (!response.ok) throw new Error(`config.json returned ${response.status}`)
      return response.json() as Promise<PublicConfig>
    })
    .catch((error: unknown) => {
      pending = undefined
      throw error
    })
  return pending
}
