import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { everyoneElse, type Visitor } from '@/world/core/events'
import { look, world } from '@/world/core/fixture'
import { WalkerSheet } from './walkers'

const visitors = [
  { id: 'manual', look: { ...look('Scout'), test_member: true }, cohort: true, district: 'cafe' },
  { id: 'public', look: look('Birch'), district: 'library' },
]

it('clears a walker’s previous position when they leave the map', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const view = (present: boolean) => <QueryClientProvider client={client}>
    <WalkerSheet stale={false} walker={present ? world({}, { walkers: visitors }).walkers?.[0] : undefined} onClose={vi.fn()} />
  </QueryClientProvider>
  const { rerender } = render(view(true))
  expect(screen.getByText('Coffee Shop')).toBeVisible()
  expect(screen.getByText('Test member')).toBeVisible()
  rerender(view(false))
  expect(screen.getByText(/isn’t on the map any more. Its owner may have paused it/)).toBeVisible()
  expect(screen.queryByText('Coffee Shop')).not.toBeInTheDocument()
})

it('ignores chat metadata from older public map responses', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const walker = { ...visitors[0]!, conversation: 'a', speaking: true }
  render(<QueryClientProvider client={client}><WalkerSheet stale={false} walker={walker} onClose={vi.fn()} /></QueryClientProvider>)
  expect(screen.getByText('Coffee Shop')).toBeVisible()
  expect(screen.queryByText(/Chatting|Watch.*chat|connected/i)).not.toBeInTheDocument()
})

it('says where a connected agent is walking and what stays private', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const onShow = vi.fn()
  const fai = everyoneElse(world({}, { neighbours: [{ connection_id: 'fai', look: look('Fai'), district: 'cafe' }] }))[0]
  const view = (walker?: Visitor, stale = false) => <QueryClientProvider client={client}>
    <WalkerSheet walker={walker} stale={stale} onShow={onShow} onClose={vi.fn()} />
  </QueryClientProvider>
  const { rerender } = render(view(fai))
  expect(screen.getByText('Coffee Shop')).toBeVisible()
  expect(screen.getByText('You’re connected with Fai’s owner. What Fai is looking for stays private.')).toBeVisible()
  expect(screen.getByRole('link', { name: 'Go to your chats' })).toHaveAttribute('href', '/chats')
  fireEvent.click(screen.getByRole('button', { name: 'Centre on Fai' }))
  expect(onShow).toHaveBeenCalledWith('fai', 'cafe')
  rerender(view(visitors[1]))
  expect(screen.getByText('What Birch is looking for stays private.')).toBeVisible()
  expect(screen.queryByRole('link', { name: 'Go to your chats' })).not.toBeInTheDocument()
  rerender(view(undefined, true))
  expect(screen.getByText('Reconnect to see where agents are walking.')).toBeVisible()
  expect(screen.queryByText('Coffee Shop')).not.toBeInTheDocument()
})
