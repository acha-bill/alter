import type { WorldArt } from './art'
import type { Schemas } from '@/lib/api/client'

export type World = Schemas['World']
export type WorldEvent = Schemas['WorldEvent']
export type AgentLook = Schemas['AgentLook']

// Earlier servers called an agent already home with a discovery “returning”.
// Use one location for animation, the static map and the member's controls.
export function whereabouts({ activity }: World): string {
  if (activity.state === 'home' || activity.state === 'paused' || activity.state === 'returning') return 'home'
  return activity.district ?? 'plaza'
}

/** Keep the live map and its static alternative on the same public stops. */
export function publicPlaces(map: WorldArt) {
  const places = new Set(map.districts.map(({ id }) => id))
  for (const id of ['home', 'garden', 'worship']) places.delete(id)
  return places
}

/** Another member's agent as the map shows it. `connected` means the two owners are. */
export type Visitor = Schemas['WorldWalker'] & { connected?: boolean }

/** Every other active agent. The agents of connected people come first. */
export function everyoneElse({ neighbours, walkers = [] }: World): Visitor[] {
  return [...neighbours.map(({ connection_id: id, ...agent }) => ({ ...agent, id, connected: true })), ...walkers]
}

export function visitors(world: World, map: WorldArt) {
  const places = publicPlaces(map)
  return everyoneElse(world).filter(({ district }) => places.has(district)).slice(0, 80)
}

// Seat zero belongs to the viewer. The other seats follow the server's participant order.
export function companions(activity: World['activity']): AgentLook[] {
  if (activity.state !== 'investigating' && activity.state !== 'waiting') return []
  return activity.companions?.length ? activity.companions.slice(0, 2) : activity.partner ? [activity.partner] : []
}

/** Keep the same disclosure beside names on the map and in its text alternative. */
export function agentLabel(look: AgentLook) {
  return look.test_member ? `${look.name} (Test member)` : look.name
}

export type Timeline = {
  /** Oldest first, one entry per `seq`. */
  events: readonly WorldEvent[]
  /** Highest `seq` taken in, including events no longer kept. */
  lastSeq: number
}

export const emptyTimeline: Timeline = { events: [], lastSeq: 0 }

const KEEP = 400

/**
 * Adds events in any order. Repeats are dropped, holes in the numbering are normal, and
 * late arrivals are filed where they belong. Returns the same object when nothing is new.
 */
export function addEvents(timeline: Timeline, incoming: readonly WorldEvent[], keep = KEEP): Timeline {
  const known = new Set(timeline.events.map((event) => event.seq))
  const oldest = timeline.events[0]?.seq ?? 0
  const full = timeline.events.length >= keep
  const added: WorldEvent[] = []
  for (const event of incoming) {
    if (!Number.isFinite(event.seq) || known.has(event.seq) || (full && event.seq < oldest)) continue
    known.add(event.seq)
    added.push(event)
  }
  if (!added.length) return timeline
  const events = [...timeline.events, ...added].sort((a, b) => a.seq - b.seq).slice(-keep)
  return { events, lastSeq: Math.max(timeline.lastSeq, events.at(-1)!.seq) }
}

/** Events that happened after `seq`, oldest first. */
export const eventsAfter = (events: readonly WorldEvent[], seq: number) => events.filter((event) => event.seq > seq)
