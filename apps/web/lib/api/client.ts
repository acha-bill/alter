import createClient from 'openapi-fetch'
import { accessToken, authClient, refreshAccessToken } from '@/lib/auth/client'
import { createApiFetch, sleep } from './fetch'
import type { components, paths } from './schema'

export type Schemas = components['schemas']

const apiFetch = createApiFetch({
  fetch: (input, init) => fetch(input, init),
  token: accessToken,
  refresh: refreshAccessToken,
  // Clears the stored session; the app guard then shows the sign-in page.
  onSignedOut: () => void authClient().then((client) => client.auth.signOut({ scope: 'local' })),
  sleep,
})

/** Typed from contracts/openapi.yaml. Failures throw ApiError, so there is no `error` to check. */
export const api = createClient<paths>({
  baseUrl: typeof window === 'undefined' ? 'http://localhost' : window.location.origin,
  fetch: apiFetch,
})

/**
 * Returns the response body and throws ApiError on failure:
 *
 *     const me = await call(api.GET('/v1/me', { signal }))
 */
export async function call<T>(request: Promise<{ data?: T }>): Promise<T> {
  return (await request).data as T
}
