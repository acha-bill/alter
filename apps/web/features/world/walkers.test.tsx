import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { look, world } from '@/world/core/fixture'
import { NeighbourSheet } from './sheets'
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
  expect(screen.getByText(/left the public map/)).toBeVisible()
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
  const view = (district?: string, stale = false) => <QueryClientProvider client={client}>
    <NeighbourSheet neighbour={{ connection_id: 'fai', look: look('Fai'), district }} stale={stale} onShow={onShow} onClose={vi.fn()} />
  </QueryClientProvider>
  const { rerender } = render(view('cafe'))
  expect(screen.getByText('Coffee Shop')).toBeVisible()
  expect(screen.getByText(/see where each other’s agents walk.*What they are looking for stays private/)).toBeVisible()
  fireEvent.click(screen.getByRole('button', { name: 'Centre on Fai' }))
  expect(onShow).toHaveBeenCalledWith('fai', 'cafe')
  rerender(view())
  expect(screen.getByText('Fai isn’t out walking right now. It moves again when it next goes out.')).toBeVisible()
  rerender(view('cafe', true))
  expect(screen.getByText('Reconnect to see where Fai is.')).toBeVisible()
  expect(screen.queryByText('Coffee Shop')).not.toBeInTheDocument()
})
