import { describe, expect, it, vi } from 'vitest'
import { ApiError } from './errors'
import { createApiFetch } from './fetch'

const json = (status: number, body: unknown, headers?: HeadersInit) => new Response(JSON.stringify(body), { status, headers })

function setup(...answers: (Response | Error)[]) {
  const sent: Request[] = []
  const deps = {
    fetch: vi.fn(async (input: RequestInfo | URL) => {
      sent.push(input as Request)
      const answer = answers.shift() ?? json(200, {})
      if (answer instanceof Error) throw answer
      return answer
    }),
    token: vi.fn(async () => 'old' as string | null),
    refresh: vi.fn(async () => 'new' as string | null),
    onSignedOut: vi.fn(),
    sleep: vi.fn(async () => undefined),
  }
  return { sent, deps, run: createApiFetch(deps) }
}
const get = () => new Request('http://alter.test/v1/me')
const post = () => new Request('http://alter.test/v1/me', { method: 'POST', body: '{"a":1}' })

describe('api fetch', () => {
  it('sends the access token', async () => {
    const { run, sent } = setup()
    await run(get())
    expect(sent[0]!.headers.get('authorization')).toBe('Bearer old')
  })

  it('refreshes once on 401 and repeats the same write', async () => {
    const { run, sent, deps } = setup(json(401, {}), json(200, {}))
    await run(post())
    expect(sent[1]!.headers.get('authorization')).toBe('Bearer new')
    expect(await sent[1]!.text()).toBe('{"a":1}')
    expect(deps.onSignedOut).not.toHaveBeenCalled()
  })

  it('ends the session when the fresh token is refused', async () => {
    const { run, deps } = setup(json(401, {}), json(401, { error: { code: 'unauthenticated', message: 'Sign in again.' } }))
    await expect(run(get())).rejects.toMatchObject({ status: 401, code: 'unauthenticated', message: 'Sign in again.' })
    expect(deps.onSignedOut).toHaveBeenCalledOnce()
    expect(deps.fetch).toHaveBeenCalledTimes(2)
  })

  it('retries a read, never a write', async () => {
    const read = setup(json(503, {}), new TypeError('network'), json(200, { ok: true }))
    expect(await (await read.run(get())).json()).toEqual({ ok: true })
    const write = setup(json(503, {}))
    await expect(write.run(post())).rejects.toBeInstanceOf(ApiError)
    expect(write.deps.fetch).toHaveBeenCalledOnce()
  })

  it('gives up after two retries and does not retry a refusal', async () => {
    const down = setup(json(500, {}), json(500, {}), json(500, {}))
    await expect(down.run(get())).rejects.toMatchObject({ status: 500, code: 'unavailable' })
    expect(down.deps.fetch).toHaveBeenCalledTimes(3)
    const missing = setup(json(404, { error: { code: 'not_found', message: 'It is gone.' } }))
    await expect(missing.run(get())).rejects.toMatchObject({ code: 'not_found' })
    expect(missing.deps.fetch).toHaveBeenCalledOnce()
  })

  it('honours retry-after up to five seconds', async () => {
    const { run, deps } = setup(json(429, {}, { 'retry-after': '60' }))
    await run(get())
    expect(deps.sleep).toHaveBeenCalledWith(5000, expect.anything())
  })

  it('reports a lost connection as offline and passes an abort through', async () => {
    const { run } = setup(new TypeError('failed'))
    await expect(run(post())).rejects.toMatchObject({ status: 0, offline: true })
    const aborted = setup(Object.assign(new Error('stop'), { name: 'AbortError' }))
    await expect(aborted.run(get())).rejects.toMatchObject({ name: 'AbortError' })
    expect(aborted.deps.fetch).toHaveBeenCalledOnce()
  })
})
