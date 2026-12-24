import { afterEach, expect, it, vi } from 'vitest'
import { request } from './api'

afterEach(() => vi.unstubAllGlobals())
it('requires a session token before any change', async () => {
  const fetch = vi.fn()
  vi.stubGlobal('fetch', fetch)
  await expect(request('/residents/1', { method: 'DELETE', body: { revision: 1 } })).rejects.toMatchObject({
    status: 401,
  })
  expect(fetch).not.toHaveBeenCalled()
})
it('keeps credentials local and does not cache or follow redirects', async () => {
  const fetch = vi.fn().mockResolvedValue(Response.json({ ok: true }))
  vi.stubGlobal('fetch', fetch)
  await request('/admins', { method: 'POST', csrf: 'synthetic', body: { profile_id: 'test' } })
  expect(fetch).toHaveBeenCalledWith(
    '/admin-api/admins',
    expect.objectContaining({
      credentials: 'same-origin',
      cache: 'no-store',
      redirect: 'manual',
      headers: expect.objectContaining({ 'X-CSRF-Token': 'synthetic' }),
    }),
  )
})
it('requires recent identity confirmation and displays server validation errors', async () => {
  vi.stubGlobal(
    'fetch',
    vi
      .fn()
      .mockResolvedValueOnce(new Response('', { status: 428 }))
      .mockResolvedValueOnce(Response.json({ error: { message: 'Conflict' } }, { status: 409 })),
  )
  await expect(request('/admins')).rejects.toMatchObject({ status: 428 })
  await expect(request('/world')).rejects.toThrow('Conflict')
})
