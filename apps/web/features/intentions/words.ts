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

export function where({ max_distance_km: km = 25, remote_ok }: Pick<IntentionInput, 'max_distance_km' | 'remote_ok'>): string {
  if (km >= ANYWHERE) return remote_ok ? 'at any distance, or online' : 'at any distance'
  return remote_ok ? `within ${km} km of your city centre, or online from anywhere` : `within ${km} km of your city centre`
}

/** One sentence with exactly the criteria the search uses. */
export function whoSentence(intention: IntentionInput): string {
  const level = intention.level && intention.level !== 'any' ? ` at ${intention.level} level` : ''
  const about = intention.topics?.length ? ` interested in ${list(intention.topics.map(topicName))}` : ''
  const time = intention.availability?.length ? ` They should be free ${when(intention.availability)}.` : ' Any time of the week is fine.'
  const group = intention.mode === 'group' ? ` I will put together a group${intention.group_size ? ` of ${intention.group_size}, counting you` : ''}.` : ''
  return `I will look for people${about}${level}, ${where(intention)}.${time}${group}`
}

export const labels = (terms: readonly Term[] | undefined) => (terms ?? []).map(({ label }) => label)

/** What the agent says about a search. Only real numbers, never encouragement. */
export function report({ status, status_reason, progress, last_explored_at }: Pick<Intention, 'status' | 'status_reason' | 'progress' | 'last_explored_at'>, agentPaused = false): string {
  const { considered, investigating, discoveries } = progress
  // Without a reason to give, the service sends a status line about the agent. The agent says that itself below.
  const note = /^(Your agent|Checking the details)/.test(progress.note ?? '') ? '' : progress.note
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
        return join(last_explored_at ? note || 'I looked, and there is nobody to compare with this yet.' : 'I am about to start. I have not compared anyone yet.')
      }
      return join(compared, investigating > 0 && `I am asking ${count(investigating, 'agent', 'agents')} about the details now.`, found, note)
  }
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

/** When the agent goes out again, or null when it will not. */
export function nextLook({ status, next_explore_at, progress }: Pick<Intention, 'status' | 'next_explore_at'> & Partial<Pick<Intention, 'progress'>>, agentPaused: boolean, now: Date): string | null {
  if (status !== 'active' || agentPaused || !next_explore_at) return null
  // The note already names the day. It counts in UTC, so a second date in local time could differ by one.
  if (progress?.note?.includes('look again on')) return null
  return new Date(next_explore_at) <= now ? 'I go out again in the next few minutes.' : `I go out again ${moment(next_explore_at, now)}.`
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
