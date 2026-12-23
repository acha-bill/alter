import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { Schemas } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import type { Me } from '@/lib/me'
import { Social } from './social'

const save = vi.hoisted(() => vi.fn())
vi.mock('@/lib/api/client', () => ({ api: { PUT: save }, call: (request: unknown) => request }))

it('keeps suggestion limits, social mode and the independent walk preference across updates', async () => {
  const client = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity } } })
  const controls: Schemas['DiscoveryControls'] = {
    serendipity_enabled: false, frequency: 'monthly', serendipity_categories: [], excluded_topics: ['test'], excluded_categories: [], max_distance_km: 50,
  }
  client.setQueryData([...keys.me, 'discovery-controls'], controls)
  client.setQueryData(keys.agent, { name: 'Pip', autonomy: 'selective' })
  save.mockImplementation(async (_path: string, { body }: { body: Schemas['DiscoveryControls'] }) => body)
  render(<QueryClientProvider client={client}><Social me={{ discoverable: true } as Me} /></QueryClientProvider>)
  expect(screen.getByText(/Selective agents/)).toBeVisible()
  expect(screen.getByText(/on hold/)).toBeVisible()
  expect(screen.getByRole('radio', { name: /Balanced/ })).toBeChecked()
  fireEvent.click(screen.getByRole('radio', { name: /Outgoing/ }))
  const walk = screen.getByRole('switch', { name: 'Chat while wandering' })
  await waitFor(() => expect(walk).not.toHaveAttribute('aria-busy'))
  fireEvent.click(walk)
  await waitFor(() => expect(walk).not.toHaveAttribute('aria-busy'))
  expect(walk).not.toBeChecked()
  expect(save).toHaveBeenLastCalledWith('/v1/discovery-controls', { body: { ...controls, social_mode: 'outgoing', spontaneous_enabled: false } })
  fireEvent.click(screen.getByRole('switch', { name: 'Allow unexpected suggestions' }))
  await waitFor(() => expect(walk).not.toHaveAttribute('aria-busy'))
  expect(save).toHaveBeenLastCalledWith('/v1/discovery-controls', { body: { ...controls, serendipity_enabled: true, social_mode: 'outgoing', spontaneous_enabled: false } })
})
