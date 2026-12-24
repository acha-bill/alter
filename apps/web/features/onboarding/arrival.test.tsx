import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { Catalog } from '@/features/agent/data'
import { notificationPromptKey, pushAccountChanged } from '@/lib/push'
import { Arrival } from './arrival'

const api = vi.hoisted(() => ({ GET: vi.fn(), PUT: vi.fn() }))
const ui = vi.hoisted(() => ({ replace: vi.fn(), toast: vi.fn(), email: true, emailEnabled: true }))
vi.mock('@/lib/api/client', () => ({ api, call: (request: unknown) => request }))
vi.mock('@/lib/auth/session', () => ({ useSession: () => ({ session: { user: { id: 'alice' } } }) }))
vi.mock('next/navigation', () => ({ useRouter: () => ({ replace: ui.replace }) }))
vi.mock('@/features/agent/data', () => ({ useAgent: () => ({ data: { name: 'Pip' } }) }))
vi.mock('@/features/agent/puppet', () => ({ Puppet: () => null, useCalm: () => true }))
vi.mock('@/lib/art', () => ({ useArt: () => ({}) }))
vi.mock('@/features/settings/use-settings', () => ({
  useNotificationOptions: () => ({ email: ui.email }),
  usePreferences: () => ({ data: { email_enabled: ui.emailEnabled } }),
}))
vi.mock('@/components', async () => ({
  Button: (await import('@/components/button')).Button,
  cx: (await import('@/components/cx')).cx,
  Brand: () => null,
  Scene: () => null,
  useToast: () => ui.toast,
}))

const notification = { permission: 'default', requestPermission: vi.fn() }
const subscription = { endpoint: 'https://example.invalid/demo', toJSON: () => ({ keys: { auth: 'a', p256dh: 'p' } }), unsubscribe: vi.fn() }
const pushManager = { getSubscription: vi.fn(), subscribe: vi.fn() }

beforeEach(() => {
  vi.clearAllMocks()
  ui.email = ui.emailEnabled = true
  api.GET.mockResolvedValue({ enabled: true, public_key: 'AQI' })
  api.PUT.mockResolvedValue(undefined)
  notification.permission = 'default'
  notification.requestPermission.mockResolvedValue('granted')
  pushManager.getSubscription.mockResolvedValue(null)
  pushManager.subscribe.mockResolvedValue(subscription)
  subscription.unsubscribe.mockResolvedValue(true)
  vi.stubGlobal('Notification', notification)
  vi.stubGlobal('PushManager', class {})
  vi.stubGlobal('isSecureContext', true)
  vi.stubGlobal('navigator', { userAgent: 'Desktop', serviceWorker: { getRegistration: async () => ({ active: true, pushManager }) } })
  pushAccountChanged('alice')
})

afterEach(() => {
  vi.useRealTimers()
  localStorage.clear()
  pushAccountChanged()
  vi.unstubAllGlobals()
})

async function arrive() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={client}>
      <Arrival catalog={{ districts: [] } as unknown as Catalog} started={{ objective: 'Find a walking partner' }} />
    </QueryClientProvider>,
  )
  return screen.findByRole('button', { name: 'Enable notifications' })
}

it('asks only on the single action, then registers and opens the World', async () => {
  const button = await arrive()
  expect(screen.getAllByRole('button')).toHaveLength(1)
  expect(button).toHaveAccessibleDescription(/we’ll email you.*Settings/)
  expect(notification.requestPermission).not.toHaveBeenCalled()
  fireEvent.click(button)
  expect(notification.requestPermission).toHaveBeenCalledOnce()
  await waitFor(() => expect(ui.replace).toHaveBeenCalledWith('/world'))
  expect(api.PUT).toHaveBeenCalledWith('/v1/notifications/push', expect.anything())
  expect(ui.toast).toHaveBeenCalledWith({ message: 'Notifications are on for this device.' })
  expect(localStorage.getItem(notificationPromptKey('alice'))).toBe('1')
  expect(localStorage.getItem(notificationPromptKey('bob'))).toBeNull()
})

it.each(['denied', 'default'])('opens the World with automatic email fallback after %s permission', async result => {
  notification.requestPermission.mockResolvedValue(result)
  fireEvent.click(await arrive())
  await waitFor(() => expect(ui.replace).toHaveBeenCalledWith('/world'))
  expect(pushManager.subscribe).not.toHaveBeenCalled()
  expect(api.PUT).not.toHaveBeenCalled()
  expect(ui.toast).toHaveBeenCalledWith({ message: 'We’ll email you if none of your devices can receive a notification.' })
  expect(localStorage.getItem(notificationPromptKey('alice'))).toBe('1')
})

it.each(['unsupported', 'unconfigured', 'network error'])('skips a pointless browser prompt if %s', async reason => {
  if (reason === 'unsupported') vi.stubGlobal('PushManager', undefined)
  if (reason === 'unconfigured') api.GET.mockResolvedValue({ enabled: false })
  if (reason === 'network error') api.GET.mockRejectedValue(new Error('offline'))
  fireEvent.click(await arrive())
  expect(ui.replace).toHaveBeenCalledWith('/world')
  expect(notification.requestPermission).not.toHaveBeenCalled()
  expect(ui.toast).toHaveBeenCalledWith({ message: 'We’ll email you if none of your devices can receive a notification.' })
})

it.each(['disabled', 'opted out'])('does not promise email when %s, even after a failed subscription', async reason => {
  ui.email = reason !== 'disabled'
  ui.emailEnabled = reason !== 'opted out'
  api.PUT.mockRejectedValue(new Error('offline'))
  const button = await arrive()
  expect(button).not.toHaveAccessibleDescription(/email/)
  fireEvent.click(button)
  await waitFor(() => expect(ui.replace).toHaveBeenCalledWith('/world'))
  expect(subscription.unsubscribe).toHaveBeenCalledOnce()
  expect(ui.toast).toHaveBeenCalledWith({ message: 'You’ll find updates in your inbox.' })
})

it('keeps an existing subscription for the same member', async () => {
  notification.permission = 'granted'
  localStorage.setItem('sayhiforme.push.owner', 'alice')
  pushManager.getSubscription.mockResolvedValue(subscription)
  fireEvent.click(await arrive())
  expect(ui.replace).toHaveBeenCalledWith('/world')
  expect(notification.requestPermission).not.toHaveBeenCalled()
  expect(pushManager.subscribe).not.toHaveBeenCalled()
  expect(subscription.unsubscribe).not.toHaveBeenCalled()
  expect(api.PUT).not.toHaveBeenCalled()
})

it('continues when the browser stalls after permission is granted', async () => {
  pushManager.subscribe.mockReturnValue(new Promise(() => {}))
  const button = await arrive()
  vi.useFakeTimers()
  fireEvent.click(button)
  await vi.advanceTimersByTimeAsync(8100)
  expect(ui.replace).toHaveBeenCalledWith('/world')
  expect(ui.toast).toHaveBeenCalledWith({ message: 'We’ll email you if none of your devices can receive a notification.' })
  expect(api.PUT).not.toHaveBeenCalled()
})
