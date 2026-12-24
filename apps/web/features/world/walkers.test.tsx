import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { look, world } from '@/world/core/fixture'
import { WalkerFinder, WalkerSheet, WatchChat } from './walkers'

const visitors = [
  { id: 'manual', look: { ...look('Scout'), test_member: true }, cohort: true, district: 'cafe' },
  { id: 'public', look: look('Birch'), district: 'library' },
]

it('locates current public appearances by agent name, without claiming a connection', () => {
  const client = new QueryClient()
  client.setQueryData(['art'], { version: 1 })
  const show = vi.fn()
  const view = (walkers = visitors) => <QueryClientProvider client={client}><WalkerFinder walkers={walkers} onShow={show} /></QueryClientProvider>
  const { rerender } = render(view())
  expect(screen.getByText(/Manual test/)).toBeVisible()
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'bIRc' } })
  expect(screen.queryByText('Scout')).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: /Show Birch/ }))
  expect(show).toHaveBeenCalledWith('public', 'library')
  rerender(view(visitors.slice(0, 1)))
  expect(screen.getByRole('status')).toHaveTextContent(/No agent by that name/)
  expect(screen.queryByText(/connected/)).not.toBeInTheDocument()
})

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

it('cycles through distinct active conversations and removes ended groups', () => {
  const show = vi.fn()
  const pair = visitors.map((w, i) => ({ ...w, district: 'cafe', conversation: 'a', speaking: i === 0 }))
  const trio = ['Bee', 'Pip', 'Rue'].map((id, i) => ({ id, look: look(id), district: 'pier', conversation: 'b', speaking: i === 1 }))
  const { rerender } = render(<WatchChat walkers={[...pair, ...trio]} onShow={show} />)
  fireEvent.click(screen.getByRole('button', { name: 'Watch live chats (2)' }))
  expect(show).toHaveBeenLastCalledWith('manual', 'cafe')
  fireEvent.click(screen.getByRole('button', { name: 'Next live chat (2)' }))
  expect(show).toHaveBeenLastCalledWith('Pip', 'pier')
  rerender(<WatchChat walkers={pair} onShow={show} />)
  expect(screen.getByRole('button', { name: 'Watch a live chat' })).toBeVisible()
  rerender(<WatchChat walkers={pair.slice(0, 1)} onShow={show} />)
  expect(screen.queryByRole('button')).toBeNull()
})
