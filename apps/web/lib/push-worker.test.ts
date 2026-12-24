import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { expect, it, vi } from 'vitest'

it('keeps untrusted details out of the lock screen and opens the signed-in inbox only', async () => {
  const events = new Map<string, (event: object) => void>()
  const showNotification = vi.fn().mockResolvedValue(undefined)
  const openWindow = vi.fn()
  const focus = vi.fn()
  const origin = 'https://example.invalid'
  const inbox = origin + '/notifications'
  const clients = { openWindow, matchAll: vi.fn().mockResolvedValue([]) }
  const self = { location: { origin }, clients, registration: { showNotification }, addEventListener: events.set.bind(events) }
  runInNewContext(readFileSync('public/sw.js', 'utf8'), { self, URL })
  let pending: Promise<unknown> | undefined
  const waitUntil = (promise: Promise<unknown>) => { pending = promise }
  const untrusted = { id: 'sensitive', body: 'message', url: 'https://elsewhere.invalid/' }
  events.get('push')!({ waitUntil, data: { json: () => untrusted } })
  await pending
  expect(showNotification).toHaveBeenCalledWith('Say Hi For Me', expect.objectContaining({ icon: '/art/icons/192.png' }))
  expect(JSON.stringify(showNotification.mock.calls)).not.toMatch(/sensitive|message|elsewhere/)
  const notification = { close: vi.fn(), data: untrusted }
  events.get('notificationclick')!({ waitUntil, notification })
  await pending
  expect(notification.close).toHaveBeenCalled()
  expect(openWindow).toHaveBeenCalledWith(inbox)
  clients.matchAll.mockResolvedValue([{ url: inbox, focus }])
  events.get('notificationclick')!({ waitUntil, notification })
  await pending
  expect(focus).toHaveBeenCalled()
  expect(openWindow).toHaveBeenCalledOnce()
})
