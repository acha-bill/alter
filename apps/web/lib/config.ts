/** Everything the browser may know about its environment. Never add a secret here. */
export type PublicConfig = {
  /** Origin that serves `/auth/v1`. Empty means this origin, through the gateway. */
  auth_url: string
  /** Supabase publishable key. Public by design. */
  auth_anon_key: string
  billing_enabled: boolean
  test_members: boolean
  environment: 'development' | 'staging' | 'production'
}

type Env = Record<string, string | undefined>

export function publicConfig(env: Env): PublicConfig {
  const environment = env.APP_ENV === 'development' || env.APP_ENV === 'staging' ? env.APP_ENV : 'production'
  return {
    auth_url: (env.PUBLIC_AUTH_URL ?? '').replace(/\/+$/, ''),
    // The local auth server ignores this key, but the Supabase client insists on one.
    auth_anon_key: env.PUBLIC_AUTH_ANON_KEY || 'local-development',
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
