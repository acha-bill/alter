import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { Schemas } from '@/lib/api/client'
import { look, world } from '@/world/core/fixture'
import { AgentChats } from './conversations'
import { PLACES } from './copy'

const { list, post } = vi.hoisted(() => ({ list: vi.fn(), post: vi.fn() }))
vi.mock('./use-world', async (original) => ({ ...await original<typeof import('./use-world')>(), useWorldConversations: list }))
vi.mock('@/lib/api/client', () => ({ api: { POST: post }, call: (result: unknown) => result }))

it('follows the same walk as turns arrive, preserving privacy and linking the finished introduction', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const at = '2026-02-01T15:00:00Z'
  const chat: Schemas['WorldConversation'] = {
    id: 'walk', spontaneous: true, status: 'talking', partner: look('Pip'), participants: [look('Pip'), { ...look('Rue'), test_member: true }],
    district: 'cafe', previous_district: 'beach', meetings: 2, checks: [], updated_at: at, discovery_id: null,
    exchange: [{ from: 'theirs', speaker: 'Pip', kind: 'question', body: null, certainty: 'unknown', created_at: at }],
  }
  const view = () => <QueryClientProvider client={client}><AgentChats agent={world().agent} initialId={chat.id} places={PLACES} /></QueryClientProvider>
  list.mockReturnValue({ data: { items: [chat] } })
  const { rerender } = render(view())
  const log = screen.getByRole('list', { name: 'Conversation history' })
  expect(log).toHaveAttribute('aria-live', 'polite')
  expect(screen.getByText('Waiting for a reply')).toBeVisible()
  expect(screen.getByText(/Milo, Pip and Rue have met twice/)).toHaveTextContent(PLACES.find(({ id }) => id === 'beach')!.name)
  expect(screen.getByText(/Some messages are private/)).toBeVisible()
  expect(screen.getByText('Test member')).toBeVisible()
  chat.exchange.push({ from: 'theirs', speaker: 'Rue', kind: 'statement', body: 'Hi', certainty: 'unknown', created_at: at })
  rerender(view())
  expect(within(log).getByText('Rue')).toBeVisible()
  expect(within(log).getAllByRole('listitem')).toHaveLength(2)
  chat.ending = true
  rerender(view())
  expect(screen.getByText(/Wrapping up/)).toBeVisible()
  expect(screen.queryByText('Waiting for a reply')).not.toBeInTheDocument()
  chat.status = 'ready'
  chat.discovery_id = 'intro'
  rerender(view())
  expect(log).toHaveAttribute('aria-live', 'off')
  expect(screen.queryByText('Waiting for a reply')).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'View introduction' })).toHaveAttribute('href', '/discoveries/intro')
  list.mockReturnValue({ data: { items: [] } })
  rerender(view())
  expect(screen.queryByRole('list', { name: 'Conversation history' })).not.toBeInTheDocument()
})

it('distinguishes search records from an agent speaking live', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  list.mockReturnValue({ data: { items: [{ ...walk, spontaneous: false, status: 'talking' }] } })
  render(<QueryClientProvider client={client}><AgentChats agent={world().agent} places={PLACES} initialId={walk.id} /></QueryClientProvider>)
  expect(screen.getByText(/Search checks/)).toBeVisible()
  expect(screen.queryByText(/Live|Waiting for a reply/)).not.toBeInTheDocument()
})

const at = '2026-02-01T15:00:00Z'
const walk: Schemas['WorldConversation'] = {
  id: 'walk', spontaneous: true, status: 'closed', partner: look('Pip'), district: 'cafe',
  checks: [], updated_at: at, discovery_id: null,
  exchange: [{ from: 'theirs', speaker: 'Pip', kind: 'statement', body: 'Hi', certainty: 'unknown', created_at: at }],
}

it.each(['investigate', 'dismiss'] as const)('keeps a private question separate from the agents’ own words and handles %s', async (decision) => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const question = 'Should I check whether meeting for a walk might work?'
  list.mockReturnValue({ data: { items: [{ ...walk, id: 'other', partner: look('Rue') }, { ...walk, owner_question: question }] } })
  post.mockReset().mockResolvedValue(undefined)
  const view = () => <QueryClientProvider client={client}><AgentChats agent={world().agent} initialId={walk.id} places={PLACES} /></QueryClientProvider>
  const { rerender } = render(view())
  expect(screen.getAllByRole('button')[0]).toHaveAccessibleName(/Pip.*Waiting for you/)
  expect(within(screen.getByRole('list', { name: 'Conversation history' })).queryByText(question)).not.toBeInTheDocument()
  const toggle = screen.getByRole('button', { name: /Pip.*Waiting for you/ })
  fireEvent.click(toggle)
  expect(within(toggle).getByText(question)).toBeVisible()
  fireEvent.click(toggle)
  expect(post).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: decision === 'investigate' ? 'Look into this' : 'Leave it here' }))
  expect(await screen.findByText(decision === 'investigate' ? /You asked Milo/ : /You chose to leave/)).toBeVisible()
  expect(post).toHaveBeenCalledExactlyOnceWith('/v1/world/conversations/{id}/decision', { params: { path: { id: 'walk' } }, body: { decision } })
  list.mockReturnValue({ data: { items: [{ ...walk, owner_question: question, owner_answer: decision }] } })
  rerender(view())
  expect(screen.queryByRole('button', { name: /Look into this|Leave it here/ })).not.toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'View introduction' })).not.toBeInTheDocument()
})

it('shows only released words after an interruption and never invents a farewell', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  list.mockReturnValue({ data: { items: [{ ...walk, interrupted: true }] } })
  render(<QueryClientProvider client={client}><AgentChats agent={world().agent} places={PLACES} initialId={walk.id} /></QueryClientProvider>)
  const log = screen.getByRole('list', { name: 'Conversation history' })
  expect(within(log).getAllByRole('listitem')).toHaveLength(1)
  expect(screen.getByText(/stopped before the next reply/)).toBeVisible()
  expect(screen.queryByText('Waiting for a reply')).not.toBeInTheDocument()
})
