import { describe, expect, it } from 'vitest'
import { merge, stillSending, timeline, withLinks, type Message, type Outgoing } from './messages'

const message = (seq: number, sender_id: string, created_at: string, client_id = `c${seq}`): Message => ({ id: `m${seq}`, seq, sender_id, client_id, body: `${seq}`, created_at }) as Message
const outgoing = (client_id: string): Outgoing => ({ client_id, body: 'hi', created_at: '2026-03-02T12:00:00', state: 'failed' })
const now = new Date('2026-03-02T12:00:00')

describe('merge', () => {
  it('orders by sequence number and keeps each message once', () => {
    const [a, b, c] = [message(1, 'x', '2026-03-02T10:00:00'), message(2, 'x', '2026-03-02T10:01:00'), message(3, 'x', '2026-03-02T10:02:00')]
    expect(merge([c, a], [b, a]).map(({ seq }) => seq)).toEqual([1, 2, 3])
  })
})

describe('stillSending', () => {
  it('drops a message whose answer was lost once it is in the history', () => {
    expect(stillSending([outgoing('c1'), outgoing('c9')], [message(1, 'me', '2026-03-02T10:00:00')]).map(({ client_id }) => client_id)).toEqual(['c9'])
  })
})

describe('timeline', () => {
  const items = [message(1, 'ana', '2026-03-01T09:00:00'), message(2, 'ana', '2026-03-01T09:02:00'), message(3, 'ana', '2026-03-02T09:00:00'), message(4, 'me', '2026-03-02T09:01:00')]
  it('separates days and marks what is new, once', () => {
    expect(timeline(items, [], { now, newAfter: 2, me: 'me' }).map(({ type }) => type)).toEqual(['day', 'message', 'message', 'day', 'new', 'message', 'message'])
  })
  it('never calls the member’s own messages new', () => {
    expect(timeline(items, [], { now, newAfter: 3, me: 'me' }).some(({ type }) => type === 'new')).toBe(false)
  })
  it('groups messages one person sent close together', () => {
    const runs = timeline(items, [], { now, newAfter: null, me: 'me' }).flatMap((entry) => (entry.type === 'message' ? [[entry.first, entry.last]] : []))
    expect(runs).toEqual([[true, false], [false, true], [true, true], [true, true]])
  })
  it('puts unsent messages last', () => {
    expect(timeline(items, [outgoing('z')], { now, newAfter: null, me: 'me' }).at(-1)).toMatchObject({ type: 'outgoing', key: 'z' })
  })
})

describe('withLinks', () => {
  it('links web addresses without the punctuation after them', () => {
    expect(withLinks('See https://a.example/x, ok?')).toEqual([{ text: 'See ' }, { text: 'https://a.example/x', href: 'https://a.example/x' }, { text: ', ok?' }])
  })
  it('never links anything that can run code', () => {
    expect(withLinks('javascript:alert(1) data:text/html,x')).toEqual([{ text: 'javascript:alert(1) data:text/html,x' }])
  })
})
