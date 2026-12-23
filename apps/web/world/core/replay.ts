import type { WorldEvent } from './events'

export type Replay = {
  /** Real events, oldest first. */
  events: WorldEvent[]
  /** How many real events were left out to keep it short. */
  omitted: number
  /** District the agent was in before the first event, or home when that is not known. */
  from: string
}

const WEIGHT: Record<WorldEvent['kind'], number> = {
  introduction_accepted: 4, discovery_ready: 4, investigation_started: 3, group_forming: 3, candidate_found: 2, search_started: 2,
  intention_activated: 2, returned_home: 1, paused: 1, resumed: 1, search_finished: 0, waiting: 0,
}

/** Chooses the moments worth watching. Nothing is ever added or reordered. */
export function buildReplay(events: readonly WorldEvent[], history: readonly WorldEvent[] = events, limit = 12): Replay | null {
  const first = events[0]
  if (!first) return null
  const moments = events.filter((event, i) => {
    const next = events[i + 1]
    return !(next && next.kind === event.kind && next.district === event.district && next.text === event.text)
  })
  const kept = moments
    .map((event, order) => ({ event, order }))
    .sort((a, b) => WEIGHT[b.event.kind] - WEIGHT[a.event.kind] || b.order - a.order)
    .slice(0, limit)
    .sort((a, b) => a.order - b.order)
    .map(({ event }) => event)
  const before = history.filter((event) => event.seq < first.seq).at(-1)
  return { events: kept, omitted: events.length - kept.length, from: before ? placeAfter(before) : 'home' }
}

function placeAfter(event: WorldEvent): string {
  return event.kind === 'paused' || event.kind === 'returned_home' || event.kind === 'discovery_ready' ? 'home' : (event.district ?? 'home')
}

const NUMBERS = ['no', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten']
const count = (n: number, one: string, many: string) => `${NUMBERS[n] ?? n} ${n === 1 ? one : many}`

/** One sentence counted from the events themselves. */
export function summarise(name: string, events: readonly WorldEvent[]): string {
  const distinct = (kind: WorldEvent['kind'], ref?: keyof WorldEvent['refs']) =>
    new Set(events.filter((event) => event.kind === kind).map((event) => (ref && event.refs[ref]) || event.id)).size
  const places = new Set(events.filter((event) => event.kind === 'search_started' && event.district && event.district !== 'home').map((event) => event.district)).size
  const talks = distinct('investigation_started', 'investigation')
  const finds = distinct('discovery_ready', 'discovery')
  const accepted = distinct('introduction_accepted', 'discovery')
  const parts = [
    places && `looked in ${count(places, 'place', 'places')}`,
    talks && `talked with ${count(talks, 'agent', 'agents')}`,
    finds && `brought back ${count(finds, 'discovery', 'discoveries')}`,
    accepted && `saw ${count(accepted, 'introduction', 'introductions')} accepted`,
  ].filter(Boolean) as string[]
  if (!parts.length) return events.at(-1)?.text ?? ''
  const list = parts.length > 1 ? `${parts.slice(0, -1).join(', ')} and ${parts.at(-1)}` : parts[0]
  return `While you were away, ${name} ${list}.`
}
