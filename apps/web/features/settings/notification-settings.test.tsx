import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { keys } from '@/lib/api/keys'
import type { Me } from '@/lib/me'
import { NotificationSettings } from './notification-settings'
import type { Preferences } from './use-settings'

const save = vi.hoisted(() => vi.fn())
vi.mock('@/lib/api/client', () => ({ api: { PUT: save }, call: (request: unknown) => request }))
vi.mock('@/lib/auth/session', () => ({ useSession: () => ({ session: { user: { id: 'alice' } } }) }))

it('lets a member turn off backup in Settings and preserves the choice when other preferences change', async () => {
  const client = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity } } })
  const preferences: Preferences = {
    email_enabled: true, email_mode: 'immediate', muted_kinds: ['summary'],
    quiet_start: null, quiet_end: null, hide_content: true,
  }
  client.setQueryData(keys.config, { email_enabled: true })
  client.setQueryData([...keys.notifications, 'preferences'], preferences)
  save.mockImplementation(async (_path: string, { body }: { body: Preferences }) => body)
  const me = { email: 'alice@example.invalid', timezone: 'UTC', plan: 'free' } as Me
  render(<QueryClientProvider client={client}><NotificationSettings me={me} /></QueryClientProvider>)
  const backup = screen.getByRole('switch', { name: 'Send me backup emails' })
  expect(backup).toBeChecked()
  expect(screen.getByRole('radio', { name: 'As it happens' })).toBeChecked()
  fireEvent.click(backup)
  expect(await screen.findByText('Saved. Email backup is off.')).toBeVisible()
  expect(backup).not.toBeChecked()
  expect(save).toHaveBeenCalledWith('/v1/notifications/preferences', { body: { ...preferences, email_enabled: false } })
  fireEvent.click(screen.getByRole('switch', { name: 'Pause alerts during quiet hours' }))
  expect(await screen.findByText('Saved. Alerts pause from 22:00 until 08:00.')).toBeVisible()
  expect(save).toHaveBeenLastCalledWith('/v1/notifications/preferences', { body: { ...preferences, email_enabled: false, quiet_start: '22:00', quiet_end: '08:00' } })
  expect(backup).not.toBeChecked()
})
