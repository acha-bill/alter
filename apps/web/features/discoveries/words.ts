import type { Discovery, Person, Summary, View } from './api'

/** Where one introduction stands, without ever saying who ended it. */
export function standing({ status, direction, via_link }: Pick<Summary, 'status' | 'direction' | 'via_link'>): string {
  switch (status) {
    case 'new':
      return via_link ? 'New. Came through your link' : direction === 'incoming' ? 'New. Their agent found you' : 'New. You have not read this yet'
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

const plain = (text: string) => text.trim().replace(/[.“”"]/g, '').toLowerCase()

/** One list of points out of reasons, checks and mismatches, each said once. A guess is never counted as a fit. */
export function evidence({ reasons, checks, mismatches = [], headline = '' }: Pick<Summary, 'reasons' | 'checks'> & { mismatches?: string[]; headline?: string }) {
  const said = new Set([plain(headline)])
  const once = (labels: readonly string[]) => labels.filter((label) => !said.has(plain(label)) && said.add(plain(label)))
  const of = (state: Summary['checks'][number]['state']) => checks.filter((check) => check.state === state).map(({ label }) => label)
  const guessed = once(reasons.filter(({ certainty }) => certainty === 'inferred').map(({ label }) => label))
  const fits = once([...reasons.filter(({ certainty }) => certainty === 'confirmed').map(({ label }) => label), ...of('met')])
  const against = plain(mismatches.join(' '))
  const misses = once([...mismatches, ...of('unmet').filter((label) => !against.includes(plain(label)))])
  return { fits, guessed, misses, unknown: once(of('unknown')) }
}

/** Both agents can have the same name. Then the other one is called by whose agent it is. */
export function tellApart<D extends { person: { first_name: string; agent: { name: string } } }>(discovery: D, mine: string): D {
  const { person } = discovery
  if (person.agent.name.trim().toLowerCase() !== mine.trim().toLowerCase()) return discovery
  return { ...discovery, person: { ...person, agent: { ...person.agent, name: `${person.first_name}’s agent` } } }
}

export const views: Record<View, { label: string; about: string }> = {
  new: { label: 'For you', about: 'Introductions your agent brought you.' },
  incoming: { label: 'Incoming', about: 'People whose agents found you.' },
  saved: { label: 'Saved', about: 'Kept for later. Nothing happens with these until you decide.' },
  history: { label: 'History', about: 'Introductions that are settled.' },
}

export type Exchange = NonNullable<Discovery['follow_ups']>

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
