import type { Place } from '@/lib/place'
import type { Intention, IntentionInput, Slot, Term } from './api'

export const slots: { value: Slot; label: string }[] = [
  { value: 'weekday_morning', label: 'Weekday mornings' },
  { value: 'weekday_afternoon', label: 'Weekday afternoons' },
  { value: 'weekday_evening', label: 'Weekday evenings' },
  { value: 'sat_morning', label: 'Saturday mornings' },
  { value: 'sat_afternoon', label: 'Saturday afternoons' },
  { value: 'sat_evening', label: 'Saturday evenings' },
  { value: 'sun_morning', label: 'Sunday mornings' },
  { value: 'sun_afternoon', label: 'Sunday afternoons' },
  { value: 'sun_evening', label: 'Sunday evenings' },
]

/** The server treats this distance as "anywhere". */
export const ANYWHERE = 20000

export const statusWords: Record<Intention['status'], string> = {
  draft: 'Not sent out yet',
  active: 'Looking',
  paused: 'Paused',
  needs_input: 'Needs your answer',
  completed: 'Done',
  cancelled: 'Cancelled',
  expired: 'Time ran out',
}

export const isOver = ({ status }: Pick<Intention, 'status'>) => status === 'completed' || status === 'cancelled' || status === 'expired'

export function list(items: readonly string[]): string {
  return items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`
}

/** "running_shoes" and "running-shoes" both read "running shoes". */
export const topicName = (topic: string) => topic.replace(/[-_]+/g, ' ')

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`
const lower = (text: string) => text.replace(/^(Weekday)/, 'weekday')

export function when(availability: readonly Slot[] | undefined): string {
  if (!availability?.length) return 'at any time'
  return `on ${list(slots.filter(({ value }) => availability.includes(value)).map(({ label }) => lower(label)))}`
}

/** place is null when none is chosen, and undefined while it is not known. */
export function where({ max_distance_km: km = 25, remote_ok }: Pick<IntentionInput, 'max_distance_km' | 'remote_ok'>, place?: Place | null): string {
  if (place === null) return remote_ok ? 'online, from anywhere' : 'once you choose a city, province or country in Settings'
  if (place?.wide) return `anywhere in ${place.name}${remote_ok ? ', or online from anywhere' : ''}`
  if (km >= ANYWHERE) return remote_ok ? 'at any distance, or online' : 'at any distance'
  return remote_ok ? `within ${km} km of your city centre, or online from anywhere` : `within ${km} km of your city centre`
}

/** One sentence with exactly the criteria the search uses. */
export function whoSentence(intention: IntentionInput, place?: Place | null): string {
  const level = intention.level && intention.level !== 'any' ? ` at ${intention.level} level` : ''
  const about = intention.topics?.length ? ` interested in ${list(intention.topics.map(topicName))}` : ''
  const time = intention.availability?.length ? ` They should be free ${when(intention.availability)}.` : ' Any time of the week is fine.'
  const group = intention.mode === 'group' ? ` I will put together a group${intention.group_size ? ` of ${intention.group_size}, counting you` : ''}.` : ''
  return `I will look for people${about}${level}, ${where(intention, place)}.${time}${group}`
}

export const labels = (terms: readonly Term[] | undefined) => (terms ?? []).map(({ label }) => label)

// Old search events can carry a limit and a date that no longer apply.
export const retiredLimit = (text: string) => /look again on |introductions your plan includes this month/i.test(text)

// Without a reason to give, the service sends a status line about the agent. The agent says that itself.
const noteOf = ({ note }: Intention['progress']) => (!note || /^(Your agent|Checking the details)/.test(note) || retiredLimit(note) ? '' : note)

/** What the agent says about a search. Only real numbers, never encouragement. */
export function report({ status, status_reason, progress, last_explored_at }: Pick<Intention, 'status' | 'status_reason' | 'progress' | 'last_explored_at'>, agentPaused = false): string {
  const { considered, investigating, discoveries } = progress
  const note = noteOf(progress)
  const found = discoveries ? `This has led to ${count(discoveries, 'introduction', 'introductions')} in your Discoveries.` : ''
  // Some introductions come from another agent, so there can be more of them than people I compared.
  const compared = considered && considered >= discoveries ? `I have compared ${count(considered, 'person', 'people')} with what you asked for.` : ''
  const join = (...parts: (string | null | undefined | false)[]) => parts.filter(Boolean).join(' ')
  switch (status) {
    case 'draft':
      return 'I have not started on this. Check the details, then send me out.'
    case 'needs_input':
      return join(status_reason ?? 'I need one more answer from you before I can go on.', compared)
    case 'paused':
      return join(status_reason ?? 'This search is paused, so I am not contacting anyone new.', compared, found)
    case 'completed':
      return join('You told me this one is done.', found || 'I did not bring you anyone for it.')
    case 'cancelled':
      return join('You cancelled this, so I stopped.', found)
    case 'expired':
      return join('The time you gave me for this ran out, so I stopped.', found || 'I did not find anyone who fitted.')
    case 'active':
      if (agentPaused) return join('You paused me, so I am not looking for anyone right now.', compared, found)
      if (!considered && !investigating && !discoveries) {
        return note || (last_explored_at ? 'I haven’t found a fit yet. I’ll keep looking as I explore the island.' : 'I’ll look for people who fit as I explore the island, even when you’re away.')
      }
      return join(compared, investigating > 0 && `I am asking ${count(investigating, 'agent', 'agents')} about the details now.`, found, note)
  }
}

/** How far the work has come, in real numbers. Empty until there is something to count. */
export function tally(goals: readonly Pick<Intention, 'progress'>[]): { value: number; label: string }[] {
  const sum = (key: 'considered' | 'investigating' | 'discoveries') => goals.reduce((all, { progress }) => all + progress[key], 0)
  const [considered, investigating, discoveries] = [sum('considered'), sum('investigating'), sum('discoveries')]
  if (!considered && !investigating && !discoveries) return []
  return [
    // Other agents bring introductions too, so fewer compared than introduced would read as a mistake.
    ...(considered >= discoveries ? [{ value: considered, label: 'compared' }] : []),
    { value: investigating, label: 'being checked' },
    { value: discoveries, label: 'introduced' },
  ]
}

/** What the numbers do not say: why it is slow, or that nothing has happened yet. */
export function remark(intention: Pick<Intention, 'progress' | 'status' | 'status_reason' | 'last_explored_at'>, agentPaused = false): string {
  if (!tally([intention]).length) return report(intention, agentPaused)
  if (intention.status === 'active' && !agentPaused) return noteOf(intention.progress)
  // A finished goal says what came of it. Without its count it would claim that nobody was found.
  const discoveries = isOver(intention) ? intention.progress.discoveries : 0
  return report({ ...intention, progress: { ...intention.progress, considered: 0, investigating: 0, discoveries } }, agentPaused)
}

const day = 86_400_000

/** "today at 14:30", "tomorrow at 09:00" or "on Friday 3 April". */
export function moment(iso: string, now: Date, timeZone?: string): string {
  const date = new Date(iso)
  const key = (value: Date) => new Intl.DateTimeFormat('en-CA', { timeZone }).format(value)
  const time = new Intl.DateTimeFormat('en-GB', { hour: '2-digit', minute: '2-digit', timeZone }).format(date)
  if (key(date) === key(now)) return `today at ${time}`
  if (key(date) === key(new Date(now.getTime() + day))) return `tomorrow at ${time}`
  if (key(date) === key(new Date(now.getTime() - day))) return `yesterday at ${time}`
  return `on ${new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long', timeZone }).format(date)}`
}

export type Weight = 'must' | 'prefer' | 'avoid'
export type Condition = Term & { weight: Weight }

export function conditionsOf(input: IntentionInput): Condition[] {
  const of = (weight: Weight, terms: readonly Term[] = []) => terms.map((term) => ({ ...term, weight }))
  return [...of('must', input.requirements), ...of('prefer', input.preferences), ...of('avoid', input.exclusions)]
}

export function termsFrom(conditions: readonly Condition[]): Required<Pick<IntentionInput, 'requirements' | 'preferences' | 'exclusions'>> {
  const of = (weight: Weight) => conditions.filter((item) => item.weight === weight).map(({ label, topic }) => ({ label, topic }))
  return { requirements: of('must'), preferences: of('prefer'), exclusions: of('avoid') }
}

export const autonomyWords = {
  selective: { label: 'Selective', effect: 'I only bring people who fit very closely. You hear from me less often.' },
  balanced: { label: 'Balanced', effect: 'I bring good fits. If something small does not match, I say so.' },
  exploratory: { label: 'Exploratory', effect: 'I also bring looser fits you might not expect. You hear from me more often, and more of them will miss.' },
} as const
