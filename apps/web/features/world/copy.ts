import type { World } from '@/world'

import redirects from '@/lib/district-redirects.json'
import landmarks from './places.json'

export const PLACES = landmarks
export type Place = Pick<(typeof PLACES)[number], 'id' | 'name' | 'purpose'>
const formerPlaces = new Map(Object.entries(redirects))
export const landmark = (id: string) => PLACES.find(place => place.id === (formerPlaces.get(id) ?? id))

const normalize = (text: string) => text.toLowerCase().normalize('NFD').replace(/[^a-z0-9]/g, '')

/** Search names first, then facilities and activities at each destination. */
export function findPlaces(query: string) {
  const q = normalize(query)
  if (!q) return []
  function score(p: (typeof PLACES)[number]) {
    const name = normalize(p.name)
    if (name === q) return 5
    if (name.startsWith(q)) return 4
    if (name.includes(q)) return 3
    if (p.search.some(text => normalize(text) === q)) return 2
    return Number(p.search.some(text => normalize(text).includes(q)) || normalize(p.purpose).includes(q))
  }
  return PLACES.map(place => ({ place, rank: score(place) })).filter(item => item.rank > 0)
    .sort((a, b) => b.rank - a.rank).map(item => item.place)
}

export function whatHappensAt(place: Place, name: string) {
  if (place.id === 'home') return `This is where ${name} lives. Talk in private, review memories or give ${name} a rest.`
  const description = landmark(place.id)?.description
  return description?.replace('Your agent comes here to look for', () => name + ' can look for') ?? `${name} comes here for ${place.purpose.toLowerCase()}.`
}

export const isStrolling = ({ activity }: World) => activity.state === 'exploring' && !activity.intention_id

export const inSentence = (place: Place) => (place.id === 'home' ? 'home' : place.name)

/** District the agent is in now. */
export function whereabouts({ activity }: World): string {
  return activity.state === 'home' || activity.state === 'paused' || activity.state === 'returning' ? 'home' : (activity.district ?? 'plaza')
}

export function activityTitle(world: World): string {
  const { agent, activity } = world
  const partner = activity.companions?.map((look) => look.name).join(' and ') || activity.partner?.name
  switch (activity.state) {
    case 'investigating':
      if (partner && activity.encounter_id) {
        if (activity.phase === 'goodbye') return `${agent.name} and ${partner} are wrapping up`
        if (activity.phase === 'greeting') return `${agent.name} just met ${partner}${(activity.meetings ?? 0) > 1 ? ' again' : ''}`
        return `${agent.name} is chatting with ${partner}`
      }
      return partner ? `${agent.name} is checking a possible introduction with ${partner}` : `${agent.name} is checking a possible match`
    case 'waiting':
      return partner ? `${agent.name} is waiting to hear from ${partner}` : `${agent.name} is waiting for an answer`
    case 'exploring':
      return isStrolling(world) && activity.text ? activity.text.replace(/\.$/, '') : `${agent.name} is looking around`
    case 'returning':
      return `${agent.name} is on the way home`
    case 'paused':
      return `${agent.name} is resting`
    default:
      return `${agent.name} is at home`
  }
}

export const isOut = (world: World) => ['exploring', 'investigating', 'waiting', 'returning'].includes(world.activity.state)

export const checkWords = { met: 'Fits', unmet: 'Does not fit', unknown: 'Not known yet' } as const

/** Compare calendar dates in the member’s time zone even on 23- and 25-hour days. */
export function updateTime(iso: string, timezone: string | undefined, now: Date) {
  const timeZone = validZone(timezone)
  const date = new Date(iso)
  const calendar = new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' })
  const localDay = (value: Date) => {
    const parts = calendar.formatToParts(value)
    const part = (name: string) => parts.find(entry => entry.type === name)!.value
    return `${part('year')}-${part('month')}-${part('day')}`
  }
  const today = localDay(now)
  const yesterday = new Date(today)
  yesterday.setUTCDate(yesterday.getUTCDate() - 1)
  const local = localDay(date)
  const day = local === today ? 'Today' : local === yesterday.toISOString().slice(0, 10) ? 'Yesterday'
    : new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', year: local.slice(0, 4) === today.slice(0, 4) ? undefined : 'numeric', timeZone }).format(date)
  const time = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', timeZone }).format(date)
  return { day, time }
}

export function when(iso: string, timezone: string | undefined, now: Date): string {
  const { day, time } = updateTime(iso, timezone, now)
  return `${day} at ${time}`
}

function validZone(timezone: string | undefined) {
  try {
    new Intl.DateTimeFormat('en', { timeZone: timezone })
    return timezone || undefined
  } catch {
    return undefined
  }
}
