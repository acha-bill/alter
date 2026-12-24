import { ApiError, errorFromResponse, isAbort } from './errors'

type Dependencies = {
  fetch: typeof fetch
  token: () => Promise<string | null>
  refresh: () => Promise<string | null>
  /** Called when a refreshed token is refused too: the session is over. */
  onSignedOut: () => void
  sleep: (ms: number, signal: AbortSignal) => Promise<void>
}

const RETRIES = 2

/** Waits, or rejects as soon as the request is aborted. */
export function sleep(ms: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) return reject(signal.reason as Error)
    const abort = () => {
      clearTimeout(timer)
      reject(signal.reason as Error)
    }
    const timer = setTimeout(() => {
      signal.removeEventListener('abort', abort)
      resolve()
    }, ms)
    signal.addEventListener('abort', abort, { once: true })
  })
}

/**
 * Adds the access token, refreshes it once on a 401, and turns every failure into an
 * ApiError. Only GET is retried: a write that timed out may already have happened.
 */
export function createApiFetch(deps: Dependencies) {
  return async function apiFetch(request: Request): Promise<Response> {
    const send = async (token: string | null) => {
      const attempt = request.clone()
      if (token) attempt.headers.set('authorization', `Bearer ${token}`)
      try {
        return await deps.fetch(attempt)
      } catch (error) {
        if (isAbort(error) || request.signal.aborted) throw error
        throw new ApiError(0, 'offline', 'We could not reach Say Hi For Me. Check your connection and try again.')
      }
    }

    const authorised = async () => {
      const token = await deps.token()
      const response = await send(token)
      if (response.status !== 401 || !token) return response
      const fresh = await deps.refresh()
      const second = fresh ? await send(fresh) : response
      if (second.status === 401) deps.onSignedOut()
      return second
    }

    for (let attempt = 0; ; attempt++) {
      let failure: ApiError
      let wait = 300 * 2 ** attempt
      try {
        const response = await authorised()
        if (response.ok) return response
        failure = await errorFromResponse(response)
        const after = Number(response.headers.get('retry-after'))
        if (after > 0) wait = Math.min(after, 5) * 1000
      } catch (error) {
        if (!(error instanceof ApiError)) throw error
        failure = error
      }
      if (request.method !== 'GET' || !failure.retryable || attempt >= RETRIES) throw failure
      await deps.sleep(wait, request.signal)
    }
  }
}
