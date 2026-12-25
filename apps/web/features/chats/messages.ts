import type { Schemas } from '@/lib/api/client'
import { dayLabel, isoDay } from '@/features/plans/when'

export type Message = Schemas['Message']

/**
 * What is known of one conversation, oldest first. `more` means older messages exist. `read` is how far it was read
 * from the server. A message the member just sent can be ahead of it, with someone else's still to be read in between.
 */
export type History = { items: Message[]; more: boolean; read: number }

/** A message on its way. `client_id` is what makes sending it again safe. */
export type Outgoing = { client_id: string; body: string; created_at: string; state: 'sending' | 'failed'; problem?: string; canRetry?: boolean }

/** Joins two lists by sequence number. Order of arrival never matters, and nothing appears twice. */
export function merge(a: readonly Message[], b: readonly Message[]): Message[] {
  const bySeq = new Map<number, Message>()
  for (const message of [...a, ...b]) bySeq.set(message.seq, message)
  return [...bySeq.values()].sort((x, y) => x.seq - y.seq)
}

/** What is still on its way. A message whose answer was lost stops being "not sent" once it shows up in the history. */
export function stillSending(outgoing: readonly Outgoing[], items: readonly Message[]): Outgoing[] {
  if (!outgoing.length) return []
  const arrived = new Set(items.map(({ client_id }) => client_id))
  return outgoing.filter(({ client_id }) => !arrived.has(client_id))
}

export type Entry =
  | { type: 'day'; key: string; label: string }
  | { type: 'new'; key: string }
  | { type: 'message'; key: string; message: Message; first: boolean; last: boolean }
  | { type: 'outgoing'; key: string; message: Outgoing; first: boolean }

const TOGETHER = 5 * 60_000

/**
 * The history with a separator for each day and one for what is new. `newAfter` is the
 * last sequence number that had been read. `first` and `last` mark the ends of a run of
 * messages by one person, so a name and a time are shown once.
 */
export function timeline(items: readonly Message[], outgoing: readonly Outgoing[], { now, newAfter, me }: { now: Date; newAfter: number | null; me: string }): Entry[] {
  const out: Entry[] = []
  let day = ''
  let marked = newAfter === null
  const separate = (iso: string) => {
    const date = new Date(iso)
    if (isoDay(date) === day) return false
    day = isoDay(date)
    out.push({ type: 'day', key: `day-${day}`, label: dayLabel(date, now) })
    return true
  }
  const joins = (a: Message | undefined, b: Message | undefined) =>
    Boolean(a && b && a.sender_id === b.sender_id && Date.parse(b.created_at) - Date.parse(a.created_at) < TOGETHER && isoDay(new Date(a.created_at)) === isoDay(new Date(b.created_at)))

  items.forEach((message, i) => {
    let apart = separate(message.created_at)
    if (!marked && message.seq > newAfter! && message.sender_id !== me) {
      marked = apart = true
      out.push({ type: 'new', key: 'new' })
    }
    // The client id is the same before and after sending, so a bubble keeps its place.
    out.push({ type: 'message', key: message.client_id, message, first: apart || !joins(items[i - 1], message), last: !joins(message, items[i + 1]) })
  })
  outgoing.forEach((message, i) => {
    const apart = separate(message.created_at)
    out.push({ type: 'outgoing', key: message.client_id, message, first: apart || i === 0 })
  })
  return out
}

/** Splits text into plain parts and web addresses. Only http and https become links. */
export function withLinks(text: string): { text: string; href?: string }[] {
  const parts: { text: string; href?: string }[] = []
  let at = 0
  for (const match of text.matchAll(/https?:\/\/[^\s<>"]+/gi)) {
    const address = match[0].replace(/[.,;:!?)\]}'’”]+$/, '')
    if (!URL.canParse(address)) continue
    if (match.index > at) parts.push({ text: text.slice(at, match.index) })
    parts.push({ text: address, href: address })
    at = match.index + address.length
  }
  if (at < text.length) parts.push({ text: text.slice(at) })
  return parts
}
