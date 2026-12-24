import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import { ToastProvider } from '@/components/feedback'
import { Devices } from './devices'

const actions = vi.hoisted(() => ({ revoke: vi.fn(), disable: vi.fn(), auth: vi.fn(), here: vi.fn() }))
vi.mock('@/lib/push', () => ({ revokeDevicePush: actions.revoke, disablePush: actions.disable }))
vi.mock('@/lib/auth/client', () => ({ accessToken: vi.fn(), refreshAccessToken: vi.fn(), authClient: async () => ({ auth: { signOut: actions.auth } }) }))
vi.mock('@/lib/auth/session', () => ({ useSession: () => ({ signOut: actions.here }) }))

beforeEach(() => {
  vi.clearAllMocks()
  actions.revoke.mockResolvedValue(undefined)
  actions.disable.mockResolvedValue(undefined)
  actions.auth.mockResolvedValue({ error: null })
  actions.here.mockResolvedValue(undefined)
  render(<QueryClientProvider client={new QueryClient()}><ToastProvider><Devices googleOnly /></ToastProvider></QueryClientProvider>)
})

it('revokes delivery before remote sign-out and leaves this device alone', async () => {
  fireEvent.click(screen.getByRole('button', { name: 'Sign out my other devices' }))
  expect(await screen.findByText(/Other devices are signed out and their notifications/)).toBeVisible()
  expect(actions.revoke).toHaveBeenCalledWith('others')
  expect(actions.revoke).toHaveBeenCalledBefore(actions.auth)
  expect(actions.auth).toHaveBeenCalledWith({ scope: 'others' })
  expect(actions.disable).not.toHaveBeenCalled()
})

it('still signs out other sessions and warns when the alert service fails', async () => {
  actions.revoke.mockRejectedValueOnce(new Error('network'))
  fireEvent.click(screen.getByRole('button', { name: 'Sign out my other devices' }))
  expect(await screen.findByText(/Other devices may still receive alerts/)).toBeVisible()
  expect(actions.auth).toHaveBeenCalledWith({ scope: 'others' })
})

it('signs out locally when remote services are offline and explains what remains', async () => {
  actions.revoke.mockRejectedValueOnce(new Error('network'))
  actions.auth.mockResolvedValueOnce({ error: new Error('network') })
  fireEvent.click(screen.getByRole('button', { name: 'Sign out everywhere, here too' }))
  fireEvent.click(screen.getByRole('button', { name: 'Sign out everywhere' }))
  await waitFor(() => expect(actions.here).toHaveBeenCalledOnce())
  expect(actions.revoke).toHaveBeenCalledWith('all')
  expect(actions.disable).toHaveBeenCalledWith(false)
  expect(actions.revoke).toHaveBeenCalledBefore(actions.auth)
  expect(actions.auth).toHaveBeenCalledWith({ scope: 'global' })
  expect(await screen.findByText(/Other devices may still receive alerts/)).toBeVisible()
})
