import type { ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook, waitFor } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { forgetConversation, useDraft, useHistory, useOutbox } from './use-chat'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('@/lib/api/client', () => ({ api: { GET: get, POST: post }, call: (request: unknown) => request }))
vi.mock('@/lib/realtime/provider', () => ({ useRealtimeStatus: () => 'live' }))

it('still shows a message that came in just before the member’s own', async () => {
  const message = (seq: number, client_id = `c${seq}`) => ({ id: `m${seq}`, seq, sender_id: 'x', client_id, body: `${seq}`, created_at: '2026-03-02T12:00:00' })
  const server = [message(1)]
  get.mockImplementation(async (_: string, { params: { query } }: { params: { query: { after?: number } } }) => ({ items: server.filter(({ seq }) => seq > (query.after ?? 0)), has_more: false }))
  post.mockImplementation(async (_: string, { body }: { body: { client_id: string } }) => {
    // Someone else's message arrives first, and the news of it only after the answer to this one.
    server.push(message(2), message(3, body.client_id))
    return server[2]
  })
  const client = new QueryClient()
  const { result } = renderHook(() => ({ history: useHistory('a'), outbox: useOutbox('a') }), {
    wrapper: ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  })
  const shown = () => result.current.history.data?.items.map(({ seq }) => seq)
  await waitFor(() => expect(shown()).toEqual([1]))
  act(() => result.current.outbox.send('hi'))
  await waitFor(() => expect(shown()).toEqual([1, 3]))
  await act(async () => { await client.invalidateQueries() })
  await waitFor(() => expect(shown()).toEqual([1, 2, 3]))
})

it('changes the draft in the same step as the typing, and keeps it for next time', () => {
  const client = new QueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
  const { result, rerender, unmount } = renderHook(({ id }) => useDraft(id), { wrapper, initialProps: { id: 'a' } })
  // Any later than this, and React resets the field and moves the cursor.
  act(() => { result.current[1]('Hello') })
  expect(result.current[0]).toBe('Hello')
  rerender({ id: 'b' })
  expect(result.current[0]).toBe('')
  unmount()
  const draft = () => renderHook(() => useDraft('a'), { wrapper }).result.current[0]
  expect(draft()).toBe('Hello')
  forgetConversation(client, 'a')
  expect(draft()).toBe('')
})
