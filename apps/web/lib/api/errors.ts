import type { Schemas } from './client'

/** The one error type screens need to handle. `message` is always safe to show. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    /** Present when a plan limit was reached: what was used, and when it starts again. */
    readonly allowance?: Schemas['Allowance'],
  ) {
    super(message)
    this.name = 'ApiError'
  }

  /** The request never reached Say Hi For Me. */
  get offline() {
    return this.status === 0
  }

  get retryable() {
    return this.status === 0 || this.status === 429 || this.status >= 500
  }
}

export const isApiError = (error: unknown): error is ApiError => error instanceof ApiError

export const isAbort = (error: unknown) => (error as { name?: unknown } | null)?.name === 'AbortError'

/** Text for any thrown value. */
export function errorMessage(error: unknown): string {
  return isApiError(error) ? error.message : 'Something went wrong on our side. Nothing was changed. Please try again.'
}

export async function errorFromResponse(response: Response): Promise<ApiError> {
  const body: unknown = await response.json().catch(() => null)
  const detail = (body as { error?: { code?: unknown; message?: unknown; allowance?: Schemas['Allowance'] } } | null)?.error
  if (typeof detail?.code === 'string' && typeof detail.message === 'string') {
    return new ApiError(response.status, detail.code, detail.message, detail.allowance)
  }
  if (response.status >= 500) {
    return new ApiError(response.status, 'unavailable', 'Say Hi For Me isn’t responding. Please try again in a moment.')
  }
  return new ApiError(response.status, 'request_failed', 'That did not work. Please try again.')
}
