import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { deviceStatus, disablePush, enablePush, pushAccountChanged, revokeDevicePush } from '@/lib/push'
import { DeviceAlerts } from './device-alerts'

const api = vi.hoisted(() => ({ GET: vi.fn(), PUT: vi.fn(), DELETE: vi.fn() }))
vi.mock('@/lib/api/client', () => ({ api, call: (request: unknown) => request }))
vi.mock('@/lib/auth/session', () => ({ useSession: () => ({ session: { user: { id: 'alice' } } }) }))
const email = vi.hoisted(() => ({ enabled: true, optedIn: false }))
vi.mock('@/features/settings/use-settings', () => ({
  useNotificationOptions: () => ({ email: email.enabled }),
  usePreferences: () => ({ data: { email_enabled: email.optedIn } }),
}))

const endpoint = 'https://example.invalid/demo'
const keys = { auth: 'demo', p256dh: 'test' }
const permission = { permission: 'default', requestPermission: vi.fn() }
const unsubscribe = vi.fn()
const subscribe = vi.fn()
const close = vi.fn()
let active = false
function mount(invitation = false) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(<QueryClientProvider client={client}><DeviceAlerts invitation={invitation} /></QueryClientProvider>)
}

beforeEach(() => {
  vi.clearAllMocks()
  active = false
  email.enabled = true
  email.optedIn = false
  const sub = { endpoint, toJSON: () => ({ keys }), unsubscribe, options: { applicationServerKey: new Uint8Array([1, 2]).buffer } }
  unsubscribe.mockImplementation(async () => { active = false; return true })
  subscribe.mockImplementation(async () => { active = true; return sub })
  const worker = {
    active: true,
    pushManager: { getSubscription: async () => active ? sub : null, subscribe },
    getNotifications: async () => [{ close }],
  }
  permission.permission = 'default'
  permission.requestPermission.mockImplementation(async () => (permission.permission = 'granted'))
  vi.stubGlobal('Notification', permission)
  vi.stubGlobal('PushManager', class {})
  vi.stubGlobal('isSecureContext', true)
  vi.stubGlobal('navigator', { userAgent: 'Desktop', serviceWorker: { getRegistration: async () => worker } })
  api.GET.mockResolvedValue({ enabled: true, public_key: 'AQI' })
  api.PUT.mockResolvedValue(undefined)
  api.DELETE.mockResolvedValue(undefined)
  pushAccountChanged('alice')
})
afterEach(() => {
  localStorage.clear()
  pushAccountChanged()
  vi.unstubAllGlobals()
})

it('asks only on a click, posts the browser keys and removes the endpoint and visible alerts on disable', async () => {
  mount()
  const enable = await screen.findByRole('button', { name: 'Turn on push notifications' })
  expect(permission.requestPermission).not.toHaveBeenCalled()
  fireEvent.click(enable)
  expect(permission.requestPermission).toHaveBeenCalledOnce()
  const off = await screen.findByRole('button', { name: 'Turn off on this device' })
  expect(subscribe).toHaveBeenCalledWith({ userVisibleOnly: true, applicationServerKey: new Uint8Array([1, 2]) })
  expect(api.PUT).toHaveBeenCalledWith('/v1/notifications/push', expect.objectContaining({ body: { endpoint, keys } }))
  fireEvent.click(off)
  await screen.findByText('Push notifications are off on this device.')
  expect(api.DELETE).toHaveBeenCalledWith('/v1/notifications/push', expect.objectContaining({ body: { endpoint } }))
  expect(unsubscribe).toHaveBeenCalledOnce()
  expect(close).toHaveBeenCalledOnce()
})

it('offers opt-in email after denial and remembers a dismissal', async () => {
  permission.requestPermission.mockImplementation(async () => (permission.permission = 'denied'))
  const view = mount(true)
  fireEvent.click(await screen.findByRole('button', { name: 'Turn on push notifications' }))
  expect(await screen.findByText(/Notifications are blocked/)).toBeVisible()
  expect(screen.getByRole('link', { name: 'Set up email backup' })).toHaveAttribute('href', '/settings/notifications#email')
  expect(subscribe).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('button', { name: 'Not now' }))
  view.unmount()
  permission.permission = 'default'
  mount(true)
  await waitFor(() => expect(api.GET).toHaveBeenCalledTimes(2))
  expect(screen.queryByText(/Notifications are blocked/)).toBeNull()
})

it('explains Home Screen installation and avoids offering unavailable email', async () => {
  vi.stubGlobal('navigator', { userAgent: 'iPhone' })
  email.enabled = false
  mount(true)
  expect(await screen.findByText(/Add to Home Screen/)).toBeVisible()
  expect(screen.getByText(/Email backup is unavailable/)).toBeVisible()
  expect(screen.queryByRole('link')).toBeNull()
  expect(permission.requestPermission).not.toHaveBeenCalled()
})

it('does not offer push when the server has no keys', async () => {
  api.GET.mockResolvedValue({ enabled: false, public_key: '' })
  mount()
  expect(await screen.findByText(/Push notifications are unavailable/)).toBeVisible()
  expect(screen.queryByRole('button')).toBeNull()
})

it('removes a new browser subscription when the server rejects registration', async () => {
  api.PUT.mockRejectedValueOnce(new Error('failed'))
  await expect(enablePush('alice', 'AQI')).rejects.toThrow('failed')
  expect(unsubscribe).toHaveBeenCalledOnce()
  expect(active).toBe(false)
})

it('stops delivery after a shared browser changes account without sending a request as the new member', async () => {
  await enablePush('alice', 'AQI')
  pushAccountChanged('bob')
  await waitFor(() => expect(unsubscribe).toHaveBeenCalledOnce())
  expect(api.DELETE).not.toHaveBeenCalled()
  expect(active).toBe(false)
})

it('cancels a permission request if the member signs out while the prompt is open', async () => {
  const started = enablePush('alice', 'AQI')
  pushAccountChanged()
  await expect(started).rejects.toThrow()
  expect(api.PUT).not.toHaveBeenCalled()
  expect(subscribe).not.toHaveBeenCalled()
})

it('stops delivery locally when signing out offline', async () => {
  await enablePush('alice', 'AQI')
  api.DELETE.mockRejectedValueOnce(new Error('offline'))
  await disablePush()
  expect(active).toBe(false)
})

it('never silently restores a registration revoked by remote sign-out', async () => {
  await enablePush('alice', 'AQI')
  const signal = new AbortController().signal
  expect(await deviceStatus('alice', signal)).toEqual({ state: 'on' })
  expect(await deviceStatus('alice', signal)).toEqual({ state: 'on' })
  expect(api.PUT).toHaveBeenCalledOnce()
  expect(permission.requestPermission).toHaveBeenCalledOnce()
})

it('offers to reconnect when the server key changed without silently replacing consent', async () => {
  await enablePush('alice', 'AQI')
  api.GET.mockResolvedValue({ enabled: true, public_key: 'AwQ' })
  mount()
  expect(await screen.findByRole('button', { name: 'Reconnect this device' })).toBeVisible()
  expect(api.PUT).toHaveBeenCalledOnce()
  expect(unsubscribe).not.toHaveBeenCalled()
})

it('preserves this endpoint only when signing out other devices', async () => {
  await enablePush('alice', 'AQI')
  await revokeDevicePush('others')
  expect(api.DELETE).toHaveBeenCalledWith('/v1/notifications/push', expect.objectContaining({ body: { scope: 'others', endpoint } }))
  expect(unsubscribe).not.toHaveBeenCalled()
  await revokeDevicePush('all')
  expect(api.DELETE).toHaveBeenLastCalledWith('/v1/notifications/push', expect.objectContaining({ body: { scope: 'all' } }))
})

it('can turn off remote delivery from a browser that does not support push', async () => {
  vi.stubGlobal('navigator', { userAgent: 'Older browser' })
  await revokeDevicePush('others')
  expect(api.DELETE).toHaveBeenCalledWith('/v1/notifications/push', expect.objectContaining({ body: { scope: 'others' } }))
})
