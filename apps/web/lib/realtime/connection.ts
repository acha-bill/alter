import type { Schemas } from '@/lib/api/client'

export type RealtimeEvent = Schemas['RealtimeEvent']
export type RealtimeStatus = 'connecting' | 'live' | 'waiting' | 'closed'

type Options = {
  url: string
  token: () => Promise<string | null>
  /** A brand-new token, for when the server refused the last one. */
  refresh: () => Promise<string | null>
  onEvent: (event: RealtimeEvent) => void
  onStatus: (status: RealtimeStatus) => void
  /** The connection is back after a gap, so anything may have been missed. */
  onCatchUp: () => void
  /** The account was suspended or deleted. The connection stays closed. */
  onInactive: () => void
  socket?: (url: string) => WebSocket
  random?: () => number
}

const FIRST_DELAY = 1_000
const LONGEST_DELAY = 30_000

// Close codes from apps/api/internal/platform/realtime.
const UNAUTHORIZED = 4401
const INACTIVE = 4403

/**
 * One WebSocket that authenticates with its first message, never the URL, and
 * reconnects with jittered backoff. Events carry ids only, so after a gap the app
 * reads current state over REST instead of replaying events.
 */
export function connectRealtime(options: Options) {
  const { url, onEvent, onStatus, onCatchUp, random = Math.random } = options
  const open = options.socket ?? ((address: string) => new WebSocket(address))
  let socket: WebSocket | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let failures = 0
  let connectedBefore = false
  let closed = false
  let refused = false
  let generation = 0

  function retry() {
    if (closed) return
    onStatus('waiting')
    const ceiling = Math.min(LONGEST_DELAY, FIRST_DELAY * 2 ** failures++)
    clearTimeout(timer)
    timer = setTimeout(() => void connect(), ceiling / 2 + random() * (ceiling / 2))
  }

  async function connect() {
    if (closed) return
    const mine = ++generation
    clearTimeout(timer)
    onStatus('connecting')
    const credential = await (refused ? options.refresh() : options.token()).catch(() => null)
    if (closed || mine !== generation) return
    if (!credential) return retry()

    const current = open(url)
    socket = current
    current.onopen = () => authenticate(current, credential)
    current.onmessage = (message) => {
      if (current !== socket) return
      const event = parse(message.data)
      if (!event) return
      if (event.type === 'ready') {
        failures = 0
        refused = false
        onStatus('live')
        if (connectedBefore) onCatchUp()
        connectedBefore = true
      }
      onEvent(event)
    }
    current.onclose = ({ code }) => {
      if (current !== socket) return
      socket = undefined
      if (code === INACTIVE) {
        close()
        return options.onInactive()
      }
      refused = code === UNAUTHORIZED
      retry()
    }
  }

  /** Skips the remaining wait, for example when the device comes back online. */
  function wake() {
    if (!closed && !socket) void connect()
  }

  /** Hands over a refreshed token so the server does not end the session when the old one expires. */
  function renew(credential: string) {
    if (socket?.readyState === 1) authenticate(socket, credential)
  }

  function close() {
    closed = true
    clearTimeout(timer)
    const current = socket
    socket = undefined
    current?.close(1000)
    onStatus('closed')
  }

  void connect()
  return { wake, renew, close }
}

function authenticate(socket: WebSocket, token: string) {
  socket.send(JSON.stringify({ type: 'auth', token }))
}

function parse(data: unknown): RealtimeEvent | null {
  if (typeof data !== 'string') return null
  try {
    const value = JSON.parse(data) as Partial<RealtimeEvent>
    return typeof value.type === 'string' ? { type: value.type, payload: value.payload ?? {} } : null
  } catch {
    return null
  }
}
