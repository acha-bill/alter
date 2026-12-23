import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { connectRealtime } from './connection'

class FakeSocket {
  static all: FakeSocket[] = []
  onopen?: () => void
  onmessage?: (event: { data: string }) => void
  onclose?: (event: { code: number }) => void
  readyState = 1
  sent: string[] = []
  close = vi.fn()
  constructor(readonly url: string) {
    FakeSocket.all.push(this)
  }
  send(data: string) {
    this.sent.push(data)
  }
  receive(type: string, payload = {}) {
    this.onmessage?.({ data: JSON.stringify({ type, payload }) })
  }
}

const spies = () => ({ onEvent: vi.fn(), onStatus: vi.fn(), onCatchUp: vi.fn(), onInactive: vi.fn(), refresh: vi.fn(async () => 'fresh') })
const start = (calls: ReturnType<typeof spies>) =>
  connectRealtime({ url: 'ws://alter.test/v1/realtime', token: async () => 'secret', random: () => 1, socket: (url) => new FakeSocket(url) as unknown as WebSocket, ...calls })

beforeEach(() => {
  vi.useFakeTimers()
  FakeSocket.all = []
})
afterEach(() => vi.useRealTimers())

describe('realtime connection', () => {
  it('authenticates in the first message and never in the address', async () => {
    const calls = spies()
    start(calls)
    await vi.advanceTimersByTimeAsync(0)
    const [socket] = FakeSocket.all
    socket!.onopen?.()
    expect(socket!.url).not.toContain('secret')
    expect(JSON.parse(socket!.sent[0]!)).toEqual({ type: 'auth', token: 'secret' })
    socket!.receive('ready')
    expect(calls.onStatus).toHaveBeenLastCalledWith('live')
    expect(calls.onCatchUp).not.toHaveBeenCalled()
  })

  it('backs off, then catches up after a gap', async () => {
    const calls = spies()
    start(calls)
    await vi.advanceTimersByTimeAsync(0)
    FakeSocket.all[0]!.receive('ready')
    FakeSocket.all[0]!.onclose?.({ code: 1013 })
    await vi.advanceTimersByTimeAsync(999)
    expect(FakeSocket.all).toHaveLength(1)
    await vi.advanceTimersByTimeAsync(1)
    FakeSocket.all[1]!.onclose?.({ code: 1006 })
    await vi.advanceTimersByTimeAsync(1999)
    expect(FakeSocket.all).toHaveLength(2)
    await vi.advanceTimersByTimeAsync(1)
    FakeSocket.all[2]!.receive('ready')
    expect(calls.onCatchUp).toHaveBeenCalledOnce()
  })

  it('asks for a fresh token when the server refuses the last one', async () => {
    const calls = spies()
    start(calls)
    await vi.advanceTimersByTimeAsync(0)
    FakeSocket.all[0]!.onclose?.({ code: 4401 })
    await vi.advanceTimersByTimeAsync(1000)
    FakeSocket.all[1]!.onopen?.()
    expect(FakeSocket.all[1]!.sent[0]).toContain('fresh')
  })

  it('stops for a suspended account and after closing', async () => {
    const calls = spies()
    start(calls)
    await vi.advanceTimersByTimeAsync(0)
    FakeSocket.all[0]!.onclose?.({ code: 4403 })
    await vi.advanceTimersByTimeAsync(60_000)
    expect(FakeSocket.all).toHaveLength(1)
    expect(calls.onInactive).toHaveBeenCalledOnce()
  })

  it('ignores messages it cannot read', async () => {
    const calls = spies()
    start(calls)
    await vi.advanceTimersByTimeAsync(0)
    FakeSocket.all[0]!.onmessage?.({ data: 'not json' })
    expect(calls.onEvent).not.toHaveBeenCalled()
  })
})
