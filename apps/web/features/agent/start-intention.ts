import { api, call, type Schemas } from '@/lib/api/client'
import { isApiError } from '@/lib/api/errors'

/** Starts a saved search. Repeating it after a lost answer is harmless. */
export async function startIntention(id: string): Promise<Schemas['Intention']> {
  try {
    return await call(api.POST('/v1/intentions/{id}/{action}', { params: { path: { id, action: 'activate' } } }))
  } catch (error) {
    if (!isApiError(error) || error.status !== 409) throw error
    const now = await call(api.GET('/v1/intentions/{id}', { params: { path: { id } } }))
    if (now.status !== 'active') throw error
    return now
  }
}
