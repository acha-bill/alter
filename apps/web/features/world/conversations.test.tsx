import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { Schemas } from '@/lib/api/client'
import { look, world } from '@/world/core/fixture'
import { AgentChats } from './conversations'
import { PLACES } from './copy'

const list = vi.hoisted(() => vi.fn())
vi.mock('./use-world', () => ({ useWorldConversations: list }))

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
  expect(screen.getByText(/Milo, Pip and Rue have met twice/)).toHaveTextContent(PLACES.find(({ id }) => id === 'beach')!.name)
  expect(screen.getByText(/Some messages are private/)).toBeVisible()
  expect(screen.getByText('Test member')).toBeVisible()
  chat.exchange.push({ from: 'theirs', speaker: 'Rue', kind: 'statement', body: 'Hi', certainty: 'unknown', created_at: at })
  rerender(view())
  expect(within(log).getByText('Rue')).toBeVisible()
  expect(within(log).getAllByRole('listitem')).toHaveLength(2)
  chat.status = 'ready'
  chat.discovery_id = 'intro'
  rerender(view())
  expect(log).toHaveAttribute('aria-live', 'off')
  expect(screen.getByRole('link', { name: 'View introduction' })).toHaveAttribute('href', '/discoveries/intro')
  list.mockReturnValue({ data: { items: [] } })
  rerender(view())
  expect(screen.queryByRole('list', { name: 'Conversation history' })).not.toBeInTheDocument()
})
