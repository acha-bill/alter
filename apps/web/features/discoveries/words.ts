import type { Discovery, Person, Summary, View } from './api'

type Allowance = { used: number; limit: number | null; resets_at: string | null }

/** Where one introduction stands, without ever saying who ended it. */
export function standing({ status, direction }: Pick<Summary, 'status' | 'direction'>): string {
  switch (status) {
    case 'new':
      return direction === 'incoming' ? 'New. Their agent found you' : 'New. You have not read this yet'
    case 'seen':
      return 'Waiting for your decision'
    case 'saved':
      return 'Saved. Nothing happens until you decide'
    case 'investigating':
      return 'Your question is on its way'
    case 'accepted':
      return 'You said yes. Waiting for an answer'
    case 'connected':
      return 'You both said yes. Your chat is open'
    case 'passed':
      return 'You passed'
    case 'closed':
      return 'Not going ahead'
  }
}

export const facts = ({ age_range, area_label, distance_band }: Person) => [age_range, area_label, distance_band].filter(Boolean).join(' · ')

/** Both agents can have the same name. Then the other one is called by whose agent it is. */
export function tellApart<D extends { person: { first_name: string; agent: { name: string } } }>(discovery: D, mine: string): D {
  const { person } = discovery
  if (person.agent.name.trim().toLowerCase() !== mine.trim().toLowerCase()) return discovery
  return { ...discovery, person: { ...person, agent: { ...person.agent, name: `${person.first_name}’s agent` } } }
}

// Counts restart at midnight UTC on the first of the month. Local time would show the day before.
const date = (iso: string) => new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'long', timeZone: 'UTC' }).format(new Date(iso))

export const usedUp = ({ used, limit }: Allowance) => limit !== null && used >= limit

export function allowanceSentence(allowance: Allowance, agent: string): string {
  const { used, limit, resets_at } = allowance
  if (limit === null) return `${agent} has brought you ${used} ${used === 1 ? 'person' : 'people'} this month. Your plan has no fixed limit.`
  const fresh = resets_at ? ` The count starts again on ${date(resets_at)}.` : ''
  if (used >= limit) return `${agent} has brought you all ${limit} people your plan includes this month.${fresh} People whose agents find you are never counted.`
  return `${agent} has brought you ${used} of the ${limit} people your plan includes this month.${fresh} People whose agents find you are never counted.`
}

export const views: Record<View, { label: string; about: string }> = {
  new: { label: 'For you', about: 'Introductions your agent brought you.' },
  incoming: { label: 'Incoming', about: 'People whose agents found you.' },
  saved: { label: 'Saved', about: 'Kept for later. Nothing happens with these until you decide.' },
  history: { label: 'History', about: 'Introductions that are settled.' },
}

export type Exchange = Discovery['exchange']

/** Questions of mine that have no reply yet. Replies come in the order the questions were asked. */
export function unanswered(exchange: Exchange): number {
  return exchange.reduce((open, { from, kind }) => {
    if (from === 'mine' && kind === 'question') return open + 1
    if (from === 'theirs' && (kind === 'answer' || kind === 'declined')) return Math.max(0, open - 1)
    return open
  }, 0)
}

export const replies = (exchange: Exchange) => exchange.filter(({ from, kind }) => from === 'theirs' && (kind === 'answer' || kind === 'declined')).length

/** Turns "Plays singles" into something the member can send or change. */
export function questionFrom(open: string): string {
  const text = open.trim()
  if (text.endsWith('?')) return text
  const inner = text.replace(/\.$/, '')
  return /^whether /i.test(inner) ? `Can you tell me ${inner.charAt(0).toLowerCase()}${inner.slice(1)}?` : `Can you tell me about this: ${inner}?`
}

export const reasons = [
  { value: 'too_far', label: 'Too far away' },
  { value: 'wrong_level', label: 'Wrong level' },
  { value: 'wrong_time', label: 'Times do not suit me' },
  { value: 'wrong_topic', label: 'Not what I asked for' },
  { value: 'not_my_kind_of_person', label: 'Not my kind of person' },
  { value: 'already_know_them', label: 'I already know them' },
  { value: 'other', label: 'Something else' },
] as const
export type Reason = (typeof reasons)[number]['value']
