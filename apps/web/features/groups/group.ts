import type { Schemas } from '@/lib/api/client'

export type Group = Schemas['Group']
export type Cadence = Group['cadence']

/** The chat opens once this many people have joined, the organiser included. */
export const TO_START = 3
export const SMALLEST = 3
export const LARGEST = 12

export const cadences: { value: Cadence; label: string; line: string }[] = [
  { value: 'once', label: 'Just once', line: 'Meets once' },
  { value: 'weekly', label: 'Every week', line: 'Meets every week' },
  { value: 'fortnightly', label: 'Every two weeks', line: 'Meets every two weeks' },
  { value: 'monthly', label: 'Every month', line: 'Meets every month' },
]
export const cadenceLine = (cadence: Cadence) => cadences.find(({ value }) => value === cadence)!.line

/** People who have joined, whoever is asking. */
export const joinedCount = (group: Group) => group.joined_count ?? group.members.length + (group.my_state === 'joined' ? 1 : 0)

/** How many more must join before the chat opens. */
export const missing = (group: Group) => Math.max(0, TO_START - joinedCount(group))

/** How many people the organiser can still ask: open places not already promised to someone. */
export const placesLeft = (group: Group) => Math.max(0, group.target_size - joinedCount(group) - (group.pending_count ?? 0))

const people = (count: number) => `${count} ${count === 1 ? 'person' : 'people'}`

/** Where a group stands, in one sentence. Says how many have not joined, never who. */
export function standing(group: Group): string {
  const joined = joinedCount(group)
  if (group.my_state === 'invited') return `You are invited. ${people(joined)} ${joined === 1 ? 'has' : 'have'} joined so far.`
  if (group.state === 'closed') return 'This group is closed.'
  if (group.my_state !== 'joined') return 'You are no longer in this group.'
  if (group.state === 'forming') return `Starts when ${TO_START} people have joined. ${people(missing(group))} to go.`
  return `${people(joined)} of ${group.target_size}, including you.`
}
