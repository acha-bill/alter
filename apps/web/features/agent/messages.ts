import type { AgentMessage } from './data'

export type About = { kind: 'intention' | 'discovery' | 'connection'; id: string }

/** A message on its way. The id stays the same on every try, so it is never sent twice. */
export type Outgoing = {
  client_id: string
  body: string
  remember: boolean
  about?: About
  /** The newest message there was when this was first sent. */
  after: string | null
  /** Set when a try failed. */
  problem?: string
}

/** Whether `outgoing` has turned up among the saved messages, newest first, perhaps after its answer was lost. */
export function arrived(outgoing: Outgoing, messages: AgentMessage[]): boolean {
  for (const { id, role, body } of messages) {
    if (id === outgoing.after) return false
    if (role === 'human' && body === outgoing.body.trim()) return true
  }
  return false
}

export type Page = { items: AgentMessage[]; next_cursor: string | null; usage: { used: number; limit: number | null; resets_at: string | null } }

/** Adds a sent message and its reply to the newest page, unless a refetch got there first. */
export function withReply(pages: Page[], message: AgentMessage, reply: AgentMessage, usage: Page['usage']): Page[] {
  const [first, ...rest] = pages
  if (!first) return [{ items: [reply, message], next_cursor: null, usage }]
  const known = new Set(first.items.map(({ id }) => id))
  return [{ ...first, items: [...[reply, message].filter(({ id }) => !known.has(id)), ...first.items], usage }, ...rest]
}

/** "Today", "Yesterday" or the date, for the lines between days. */
export function dayLabel(iso: string, now = new Date()): string {
  const day = new Date(iso)
  const midnight = (date: Date) => new Date(date.getFullYear(), date.getMonth(), date.getDate()).getTime()
  const ago = Math.round((midnight(now) - midnight(day)) / 86_400_000)
  if (ago === 0) return 'Today'
  if (ago === 1) return 'Yesterday'
  return new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', ...(day.getFullYear() !== now.getFullYear() && { year: 'numeric' }) }).format(day)
}

/** "tomorrow at 00:00", "at 14:30" or "on 2 March at 00:00". */
export function whenResets(iso: string, now = new Date()): string {
  const at = new Date(iso)
  const time = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit' }).format(at)
  const label = dayLabel(iso, now)
  if (label === 'Today') return `at ${time}`
  const next = new Date(now)
  next.setDate(now.getDate() + 1)
  if (next.toDateString() === at.toDateString()) return `tomorrow at ${time}`
  return `on ${new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long' }).format(at)} at ${time}`
}

export function newId(): string {
  if (typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  // Missing on plain http, such as a phone testing over the local network.
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6]! & 0x0f) | 0x40
  bytes[8] = (bytes[8]! & 0x3f) | 0x80
  return [...bytes].map((byte) => byte.toString(16).padStart(2, '0')).join('').replace(/(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-')
}
