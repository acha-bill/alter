import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { Schemas } from '@/lib/api/client'
import { look, world } from '@/world/core/fixture'
import { AgentUpdates } from './conversations'
import { PLACES, updateTime } from './copy'
import { groupUpdates } from './update-inbox'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('@/lib/api/client', () => ({ api: { GET: get }, call: (request: unknown) => request }))

const now = new Date('2026-03-09T04:30:00Z')
const chat: Schemas['WorldConversation'] = {
  id: '00000000-0000-4000-a000-000000000001', spontaneous: true, partner: look('Pip'), district: 'cafe', status: 'closed',
  updated_at: now.toISOString(), checks: [], discovery_id: null, exchange: [],
}
const pending = { ...chat, id: 'decision', owner_question: 'Look into this?', partner: look('Reed') }
const older = { ...chat, id: 'older', updated_at: '2026-03-08T10:00:00Z', partner: look('Willow') }
const counts = { all: 12, pending: 1, introductions: 3, chats: 9, checks: 3 }

function open(initialId?: string) {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  render(<QueryClientProvider client={client}><AgentUpdates showTranscripts initialId={initialId} agent={world().agent} places={PLACES} /></QueryClientProvider>)
}

it('groups decisions separately and compares local calendar days across clock changes', () => {
  const timezone = 'America/Toronto'
  const groups = groupUpdates([pending, chat, older], undefined, timezone, now)
  expect(groups.map(([label]) => label)).toEqual(['Needs your decision', 'Today', 'Yesterday'])
  expect(updateTime('2026-03-08T04:30:00Z', timezone, now).day).toBe('7 March')
  expect(updateTime('2025-03-08T10:00:00Z', timezone, now).day).toBe('8 March 2025')
  expect(groupUpdates([chat, older], chat, timezone, now).flatMap(([, rows]) => rows)).toEqual([chat, older])
})

it('fetches an older linked update once, then drops focus and its transcript when filtering', async () => {
  get.mockReset().mockImplementation(async (path: string, { params }) => {
    if (path.endsWith('/transcript')) return { items: [] }
    if (params.query.filter === 'pending') return { items: [pending], counts, next_cursor: null }
    return { items: [pending, older], focused: chat, counts, next_cursor: 'next' }
  })
  open(chat.id)
  expect(await screen.findByRole('button', { name: /Pip/ })).toHaveAttribute('aria-expanded', 'true')
  expect(await screen.findByText('There are no messages to show.')).toBeVisible()
  expect(get.mock.calls[0]![1].params.query).toMatchObject({ limit: 8, filter: 'all', focus: chat.id })
  fireEvent.click(screen.getByRole('button', { name: 'Needs you 1' }))
  expect(await screen.findByRole('button', { name: /Reed/ })).toBeVisible()
  expect(screen.queryByRole('button', { name: /Pip/ })).not.toBeInTheDocument()
  expect(get.mock.lastCall![1].params.query.focus).toBeUndefined()
  expect(get.mock.calls.filter(([url]) => url.endsWith('/transcript'))).toHaveLength(1)
})

it('replaces pages, resets cursors on search, and preserves the chosen filter and server counts', async () => {
  get.mockReset().mockImplementation(async (_path: string, { params: { query } }) => {
    if (query.q) return { items: [], counts: { ...counts, all: 2, checks: 0 }, next_cursor: null }
    if (query.cursor) return { items: [older], counts, next_cursor: null }
    return { items: [chat], counts, next_cursor: 'after-first' }
  })
  open()
  fireEvent.click(await screen.findByRole('button', { name: 'Search checks 3' }))
  fireEvent.click(await screen.findByRole('button', { name: 'Older updates' }))
  expect(await screen.findByRole('button', { name: /Willow/ })).toBeVisible()
  expect(screen.queryByRole('button', { name: /Pip/ })).not.toBeInTheDocument()
  expect(get.mock.lastCall![1].params.query).toMatchObject({ cursor: 'after-first', filter: 'checks' })
  fireEvent.click(screen.getByRole('button', { name: 'Newer updates' }))
  expect(await screen.findByRole('button', { name: /Pip/ })).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Older updates' }))
  await screen.findByRole('button', { name: /Willow/ })
  const search = screen.getByRole('searchbox', { name: 'Search by agent name' })
  const before = get.mock.calls.length
  fireEvent.change(search, { target: { value: 'x' } })
  fireEvent.change(search, { target: { value: '  xyz ' } })
  expect(await screen.findByText('No matching updates')).toBeVisible()
  expect(get).toHaveBeenCalledTimes(before + 1)
  expect(get.mock.lastCall![1].params.query).toMatchObject({ q: 'xyz', filter: 'checks', cursor: undefined })
  expect(screen.getByRole('button', { name: 'Search checks 0' })).toHaveAttribute('aria-pressed', 'true')
  fireEvent.click(screen.getByRole('button', { name: 'Show all updates' }))
  await waitFor(() => expect(screen.getByRole('button', { name: 'All 12' })).toHaveAttribute('aria-pressed', 'true'))
  expect(search).toHaveValue('')
})
