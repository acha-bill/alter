// Cache only the Say Hi For Me offline page and illustration. Never store API or private responses.
const CACHE = 'alter-offline-1'
const OFFLINE = '/offline.html'
const PICTURE = '/art/spots/offline.webp'

self.addEventListener('install', (event) => {
  const save = async () => {
    const cache = await caches.open(CACHE)
    await cache.add(new Request(OFFLINE, { cache: 'reload' }))
    await cache.add(PICTURE).catch(() => undefined) // The page is complete without it.
    await self.skipWaiting()
  }
  event.waitUntil(save())
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((names) => Promise.all(names.filter((name) => name !== CACHE).map((name) => caches.delete(name))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  if (new URL(event.request.url).pathname === PICTURE) {
    event.respondWith(caches.match(PICTURE).then((saved) => saved ?? fetch(event.request)))
    return
  }
  if (event.request.mode !== 'navigate') return
  event.respondWith(fetch(event.request).catch(async () => (await caches.match(OFFLINE)) ?? Response.error()))
})

// Push data is never used for display or navigation. The signed-in inbox is
// the only place where the member's identity and private details are shown.
self.addEventListener('push', (event) => {
  event.waitUntil(self.registration.showNotification('Say Hi For Me', {
    body: 'You have a new update. Tap to open your notifications.',
    icon: '/art/icons/192.png',
    tag: 'sayhiforme-updates',
    renotify: true,
  }))
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const inbox = new URL('/notifications', self.location.origin).href
  event.waitUntil((async () => {
    const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
    const open = windows.find((client) => client.url === inbox)
    if (open) return open.focus()
    return self.clients.openWindow(inbox)
  })())
})
