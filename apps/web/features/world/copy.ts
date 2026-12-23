import type { World } from '@/world'

/** Shown until the catalog arrives, so the map is never without names. */
export const PLACES = [
  { id: 'home', name: 'Home', purpose: 'Your agent’s private place' },
  { id: 'plaza', name: 'The Plaza', purpose: 'General discovery' },
  { id: 'cafe', name: 'The Café', purpose: 'Friendship, parenthood and conversation' },
  { id: 'arena', name: 'The Arena', purpose: 'Sports' },
  { id: 'district', name: 'The District', purpose: 'Business and professional connections' },
  { id: 'garden', name: 'The Garden', purpose: 'Relationships' },
  { id: 'library', name: 'The Library', purpose: 'Learning and mentorship' },
  { id: 'harbour', name: 'The Harbour', purpose: 'Travel and international connections' },
  { id: 'pavilion', name: 'The Pavilion', purpose: 'Entertainment and nights out' },
  { id: 'studio', name: 'The Studio', purpose: 'Creative work' },
  { id: 'market', name: 'The Market', purpose: 'Local community' },
  { id: 'greenhouse', name: 'The Greenhouse', purpose: 'Volunteering' },
  { id: 'trail', name: 'The Trail', purpose: 'Fitness' },
  { id: 'beach', name: 'The Beach', purpose: 'Shared activities' },
]
export type Place = (typeof PLACES)[number]

const what: Record<string, (name: string) => string> = {
  home: (name) => `This is where ${name} lives. You talk here in private, and ${name} rests here when paused.`,
  plaza: (name) => `${name} comes here for requests that don’t belong to one particular place.`,
  cafe: (name) => `${name} comes here to look for new friends, other parents and good conversation.`,
  arena: (name) => `${name} can look for a teammate, a practice partner or a group that plays for fun.`,
  district: (name) => `${name} comes here to look for co-founders, colleagues and professional contacts.`,
  garden: (name) => `${name} comes here only if you allow introductions for a relationship. Only you can see it here.`,
  library: (name) => `${name} comes here to look for mentors, study partners and people to practise with.`,
  harbour: (name) => `${name} comes here to look for travel companions and people who know the places you’re visiting.`,
  pavilion: (name) => `${name} can find someone to join you for a film, a concert or a night out.`,
  studio: (name) => `${name} comes here to look for people to make things with.`,
  market: (name) => `New in town? ${name} can help you meet neighbours and other newcomers, or find people who speak your language.`,
  greenhouse: (name) => `Want to plant trees or help at a food bank? ${name} can look for people to volunteer with.`,
  trail: (name) => `What’s your pace? ${name} can look for a walking buddy, a running partner or someone to work out with.`,
  beach: (name) => `Have a plan and want some company? ${name} can look for someone to join you for a picnic, a class or a day trip.`,
}

export const whatHappensAt = (place: Place, name: string) => what[place.id]?.(name) ?? `${name} comes here for ${place.purpose.toLowerCase()}.`

export const onSouthCoast = (district: string) => ['market', 'greenhouse', 'trail', 'beach'].includes(district)

/** "The Café" in the middle of a sentence. */
export const inSentence = (place: Place) => (place.id === 'home' ? 'home' : place.name.replace(/^The /, 'the '))

/** District the agent is in now. */
export function whereabouts({ activity }: World): string {
  return activity.state === 'home' || activity.state === 'paused' || activity.state === 'returning' ? 'home' : (activity.district ?? 'plaza')
}

export function activityTitle(world: World): string {
  const { agent, activity } = world
  const partner = activity.partner?.name
  switch (activity.state) {
    case 'investigating':
      return partner ? `${agent.name} is talking to ${partner}` : `${agent.name} is checking a possible match`
    case 'waiting':
      return partner ? `${agent.name} is waiting to hear from ${partner}` : `${agent.name} is waiting for an answer`
    case 'exploring':
      return `${agent.name} is looking around`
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

/** "Today at 14:05", "Yesterday at 09:30" or "3 March at 18:00", where the member lives. */
export function when(iso: string, timezone: string | undefined, now: Date): string {
  const zone = validZone(timezone)
  const date = new Date(iso)
  const day = (value: Date) => new Intl.DateTimeFormat('en-CA', { timeZone: zone }).format(value)
  const time = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', timeZone: zone }).format(date)
  if (day(date) === day(now)) return `Today at ${time}`
  if (day(date) === day(new Date(now.getTime() - 86_400_000))) return `Yesterday at ${time}`
  return `${new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', timeZone: zone }).format(date)} at ${time}`
}

function validZone(timezone: string | undefined) {
  try {
    new Intl.DateTimeFormat('en', { timeZone: timezone })
    return timezone || undefined
  } catch {
    return undefined
  }
}
