import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { Schemas } from '@/lib/api/client'
import { ApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { look, world } from '@/world/core/fixture'
import { AgentUpdates } from './conversations'
import { PLACES } from './copy'

const { list, post, get } = vi.hoisted(() => ({ list: vi.fn(), post: vi.fn(), get: vi.fn() }))
vi.mock('./use-world', async (original) => ({ ...await original<typeof import('./use-world')>(), useWorldConversations: list }))
vi.mock('@/lib/api/client', () => ({ api: { POST: post, GET: get }, call: (result: unknown) => result }))

it('keeps the World sheet free of transcripts and links to the finished chat in Agent updates', () => {
  get.mockReset()
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const at = '2026-02-01T15:00:00Z'
  const chat: Schemas['WorldConversation'] = {
    id: 'walk', spontaneous: true, status: 'talking', partner: look('Pip'), participants: [look('Pip'), { ...look('Rue'), test_member: true }],
    district: 'cafe', previous_district: 'beach', meetings: 2, checks: [], updated_at: at, discovery_id: null,
    exchange: [{ from: 'theirs', speaker: 'Pip', kind: 'question', body: null, certainty: 'unknown', created_at: at }],
  }
  const view = () => <QueryClientProvider client={client}><AgentUpdates agent={world().agent} initialId={chat.id} places={PLACES} /></QueryClientProvider>
  list.mockReturnValue({ data: { items: [chat] } })
  const { rerender } = render(view())
  expect(screen.queryByRole('list', { name: 'Conversation history' })).not.toBeInTheDocument()
  expect(screen.getByText(/In progress/)).toBeVisible()
  expect(screen.getByText(/Milo, Pip and Rue have met twice/)).toHaveTextContent(PLACES.find(({ id }) => id === 'beach')!.name)
  expect(screen.getByText('Test member')).toBeVisible()
  chat.exchange.push({ from: 'theirs', speaker: 'Rue', kind: 'statement', body: 'Hi', certainty: 'unknown', created_at: at })
  rerender(view())
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  chat.ending = true
  rerender(view())
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  chat.status = 'ready'
  chat.discovery_id = 'intro'
  rerender(view())
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  expect(screen.queryByRole('list', { name: 'Conversation history' })).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Pip.*Rue/ }))
  expect(screen.queryByText(/Hi/)).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Pip.*Rue/ }))
  expect(screen.getByRole('link', { name: 'View introduction' })).toHaveAttribute('href', '/discoveries/intro')
  expect(screen.getByRole('link', { name: 'Read transcript in Agent updates' })).toHaveAttribute('href', '/discoveries?view=chats&chat=walk')
  expect(get).not.toHaveBeenCalled()
  list.mockReturnValue({ data: { items: [] } })
  rerender(view())
  expect(screen.queryByRole('list', { name: 'Conversation history' })).not.toBeInTheDocument()
})

it('keeps search checks available', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  list.mockReturnValue({ data: { items: [{ ...walk, spontaneous: false, status: 'talking' }] } })
  render(<QueryClientProvider client={client}><AgentUpdates agent={world().agent} places={PLACES} initialId={walk.id} /></QueryClientProvider>)
  expect(screen.getByText(/Search checks/)).toBeVisible()
  expect(screen.queryByText(/Hi|Live|Waiting for a reply/)).not.toBeInTheDocument()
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
  const view = () => <QueryClientProvider client={client}><AgentUpdates agent={world().agent} initialId={walk.id} places={PLACES} /></QueryClientProvider>
  const { rerender } = render(view())
  expect(screen.getAllByRole('button')[0]).toHaveAccessibleName(/Pip.*Waiting for you/)
  expect(within(screen.getByRole('region', { name: 'Private question' })).getByText(question)).toBeVisible()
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

it('shows interruptions without exposing the exchange', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  list.mockReturnValue({ data: { items: [{ ...walk, interrupted: true }] } })
  render(<QueryClientProvider client={client}><AgentUpdates agent={world().agent} places={PLACES} initialId={walk.id} /></QueryClientProvider>)
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  expect(screen.getByText(/ended early/)).toBeVisible()
  expect(screen.queryByText('Waiting for a reply')).not.toBeInTheDocument()
})

const transcript: Schemas['IslandTranscriptTurn'][] = [
  { from: 'theirs', speaker: 'Pip', body: 'Which trail?', kind: 'question', certainty: 'unknown', created_at: at },
  { from: 'mine', speaker: 'Milo', body: 'The lakeshore path.', kind: 'statement', certainty: 'unknown', created_at: at },
  { from: 'theirs', speaker: 'Rue', body: 'Thanks for the tip!', kind: 'statement', certainty: 'unknown', created_at: at },
]

it('requests only an expanded finished chat and discards the transcript on revocation', async () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const agent = world().agent
  list.mockReturnValue({ data: { items: [{ ...walk, participants: [look('Pip'), look('Rue')] }] } })
  get.mockReset().mockResolvedValueOnce({ items: transcript }).mockRejectedValue(new ApiError(404, 'missing', 'Unavailable'))
  render(<QueryClientProvider client={client}><AgentUpdates showTranscripts agent={agent} places={PLACES} /></QueryClientProvider>)
  const toggle = screen.getByRole('button', { name: /Pip.*Rue/ })
  expect(get).not.toHaveBeenCalled()
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  fireEvent.click(toggle)
  const history = await screen.findByRole('list', { name: 'Conversation history' })
  expect(get).toHaveBeenCalledExactlyOnceWith('/v1/world/conversations/{id}/transcript', {
    params: { path: { id: walk.id } }, cache: 'no-store', signal: expect.any(AbortSignal),
  })
  const lines = within(history).getAllByRole('listitem')
  expect(lines).toHaveLength(3)
  transcript.forEach((turn, i) => {
    expect(lines[i]).toHaveTextContent(turn.speaker)
    expect(lines[i]).toHaveTextContent(turn.body)
  })
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  await act(() => client.invalidateQueries({ queryKey: keys.world }))
  expect(await screen.findByText('This transcript is no longer available.')).toBeVisible()
  expect(screen.queryByText(transcript[0]!.body)).not.toBeInTheDocument()
})

it('rechecks a deep link before showing an interrupted chat and clears it when collapsed', async () => {
  const client = new QueryClient()
  const agent = world().agent
  client.setQueryData(['art'], { version: 1 })
  client.setQueryData([...keys.world, 'transcript', agent.id, walk.id], { items: [transcript[2]] })
  list.mockReturnValue({ data: { items: [{ ...walk, interrupted: true }] } })
  get.mockReset().mockResolvedValueOnce({ items: transcript.slice(0, 2) }).mockRejectedValueOnce(new ApiError(403, 'denied', 'Unavailable'))
  render(<QueryClientProvider client={client}><AgentUpdates showTranscripts initialId={walk.id} agent={agent} places={PLACES} /></QueryClientProvider>)
  expect(screen.queryByText(transcript[2]!.body)).not.toBeInTheDocument()
  expect(await screen.findByText(transcript[0]!.body)).toBeVisible()
  const toggle = screen.getByRole('button', { name: /Pip.*Interrupted/ })
  fireEvent.click(toggle)
  expect(screen.queryByText(transcript[0]!.body)).not.toBeInTheDocument()
  fireEvent.click(toggle)
  expect(screen.queryByText(transcript[0]!.body)).not.toBeInTheDocument()
  expect(await screen.findByText('This transcript is no longer available.')).toBeVisible()
  expect(get).toHaveBeenCalledTimes(2)
})

it('never requests active chats or search checks, including when stale list data contains text', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  list.mockReturnValue({ data: { items: [
    { ...walk, status: 'talking', ending: true },
    { ...walk, id: 'search', spontaneous: false, partner: look('Rue') },
  ] } })
  get.mockReset()
  render(<QueryClientProvider client={client}><AgentUpdates showTranscripts initialId={walk.id} agent={world().agent} places={PLACES} /></QueryClientProvider>)
  expect(screen.getByText(/transcript will be available after/)).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: /Rue/ }))
  expect(screen.getByText(/automatic checks/)).toBeVisible()
  expect(screen.queryByText('Hi')).not.toBeInTheDocument()
  expect(get).not.toHaveBeenCalled()
})
