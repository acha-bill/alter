import { api, call } from '@/lib/api/client'

// A browser has one subscription per service worker. Never reuse a previous
// account's permission as consent, or persist endpoints or delivery keys here.
const ownerKey = 'sayhiforme.push.owner'
let currentMember: string | undefined
let registering: AbortController | undefined

export function notificationPromptKey(member: string) {
  return `sayhiforme.push.dismissed.${member}`
}

function applicationKey(value: string) {
  const bytes = atob(value.replace(/-/g, '+').replace(/_/g, '/'))
  return Uint8Array.from(bytes, (c) => c.charCodeAt(0))
}

async function saveSubscription(member: string, subscription: PushSubscription, signal: AbortSignal) {
  const { endpoint } = subscription
  const { auth, p256dh } = subscription.toJSON().keys ?? {}
  if (!auth || !p256dh) throw new Error('Missing subscription keys')
  if (currentMember !== member) throw new Error('Account changed')
  signal.throwIfAborted()
  await call(api.PUT('/v1/notifications/push', { body: { endpoint, keys: { auth, p256dh } }, signal }))
  signal.throwIfAborted()
}

export function pushSupport(): 'install' | 'unsupported' | 'denied' | 'supported' {
  const ios = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
  if (ios && !(navigator as Navigator & { standalone?: boolean }).standalone && !window.matchMedia?.('(display-mode: standalone)').matches) return 'install'
  if (!window.isSecureContext || !navigator.serviceWorker || !window.PushManager || !window.Notification) return 'unsupported'
  if (Notification.permission === 'denied') return 'denied'
  return 'supported'
}

async function registration() {
  // On the first visit registration and the preferences query may race.
  const worker = await navigator.serviceWorker.getRegistration('/')
  if (worker?.active) return worker
  return Promise.race([
    navigator.serviceWorker.ready,
    new Promise<undefined>((resolve) => setTimeout(resolve, 5000)),
  ])
}

// A stalled browser API (including pushManager.subscribe) must not trap a
// member on the arrival screen. Never time out the member's permission choice.
async function withDeviceDeadline<T>(request: AbortController, operation: Promise<T>) {
  let timer: ReturnType<typeof setTimeout> | undefined
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      request.abort()
      reject(new Error('Device check timed out'))
    }, 8000)
  })
  try {
    return await Promise.race([operation, timeout])
  } finally {
    clearTimeout(timer)
  }
}

export async function deviceStatus(member: string, signal: AbortSignal) {
  const request = new AbortController()
  const cancel = () => request.abort()
  signal.throwIfAborted()
  signal.addEventListener('abort', cancel, { once: true })
  try {
    return await withDeviceDeadline(request, readDeviceStatus(member, request.signal))
  } finally {
    signal.removeEventListener('abort', cancel)
  }
}

async function readDeviceStatus(member: string, signal: AbortSignal) {
  const support = pushSupport()
  if (support !== 'supported') return { state: support } as const
  const { enabled, public_key } = await call(api.GET('/v1/notifications/push', { signal }))
  if ((!enabled || !public_key) && localStorage.getItem(ownerKey) !== member) return { state: 'unavailable' as const }
  const worker = await registration()
  if (!worker?.pushManager) return { state: 'unavailable' as const }
  const subscription = await worker.pushManager.getSubscription()
  if (subscription && Notification.permission === 'granted' && localStorage.getItem(ownerKey) === member) {
    if (!enabled || !public_key) return { state: 'paused' as const }
    const subscribedKey = subscription.options?.applicationServerKey
    const expected = applicationKey(public_key)
    if (subscribedKey && (subscribedKey.byteLength !== expected.length || new Uint8Array(subscribedKey).some((b, i) => b !== expected[i]))) {
      return { state: 'rotated' as const, publicKey: public_key }
    }
    // A remote sign-out can remove this endpoint while the JWT is still
    // valid. Merely visiting settings must never restore a revoked device.
    return { state: 'on' as const }
  }
  if (!enabled || !public_key) return { state: 'unavailable' as const }
  return { state: 'off' as const, publicKey: public_key }
}

// Invoke directly from a click. Safari requires a user gesture for this prompt.
export async function enablePush(member: string, publicKey: string) {
  if (currentMember !== member || !publicKey) throw new Error('Account changed')
  const request = new AbortController()
  registering?.abort()
  registering = request
  const permission = Notification.permission === 'granted' ? 'granted' : await Notification.requestPermission()
  if (permission !== 'granted') return permission
  request.signal.throwIfAborted()
  await withDeviceDeadline(request, subscribe(member, publicKey, request.signal))
  return permission
}

async function subscribe(member: string, publicKey: string, signal: AbortSignal) {
  const worker = await registration()
  if (!worker?.pushManager) throw new Error('Service worker unavailable')
  const old = await worker.pushManager.getSubscription()
  signal.throwIfAborted()
  if (old && !(await old.unsubscribe())) throw new Error('Cannot replace subscription')
  signal.throwIfAborted()
  const subscription = await worker.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: applicationKey(publicKey),
  })
  try {
    await saveSubscription(member, subscription, signal)
    localStorage.setItem(ownerKey, member)
  } catch (error) {
    await subscription.unsubscribe().catch(() => false)
    throw error
  }
}

// Stop browser delivery even when the session expired or the API is offline.
// Invalid endpoints are also pruned by the server on the next delivery.
export async function disablePush(tellServer = true) {
  registering?.abort()
  const worker = await navigator.serviceWorker?.getRegistration('/')
  if (!worker?.pushManager) return
  const subscription = await worker.pushManager.getSubscription()
  const open = await worker.getNotifications?.().catch(() => [])
  open?.forEach((notice) => notice.close())
  if (subscription) {
    const server = tellServer
      ? call(api.DELETE('/v1/notifications/push', { body: { endpoint: subscription.endpoint }, signal: AbortSignal.timeout(4000) })).then(() => true, () => false)
      : Promise.resolve(false)
    const browser = await subscription.unsubscribe().catch(() => false)
    if (!(await server) && !browser) throw new Error('Could not turn off notifications')
  }
  localStorage.removeItem(ownerKey)
}

// Remove server delivery before the access token goes away. On a browser
// without a subscription there is no endpoint to preserve.
export async function revokeDevicePush(scope: 'others' | 'all') {
  let endpoint: string | undefined
  if (scope === 'others') {
    const worker = await navigator.serviceWorker?.getRegistration('/')
    endpoint = (await worker?.pushManager?.getSubscription())?.endpoint
  }
  const body = scope === 'others' && endpoint ? { scope, endpoint } : { scope }
  await call(api.DELETE('/v1/notifications/push', { body, signal: AbortSignal.timeout(4000) }))
}

// Called synchronously by the auth listener, including expiry and cross-tab
// changes. Never issue authenticated API requests from inside that callback.
export function pushAccountChanged(member?: string) {
  if (currentMember !== member) registering?.abort()
  currentMember = member
  try {
    const owner = localStorage.getItem(ownerKey)
    if (owner && owner !== member) void disablePush(false).catch(() => undefined)
  } catch {
    // Storage may be disabled in a private window. Sign-in must still work.
  }
}
