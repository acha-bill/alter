import { SLOTS, type Memory } from '@/features/memories/copy'

export const INTERESTS = ['Music', 'Reading', 'Cooking', 'Hiking', 'Art', 'Games', 'Travel', 'Technology', 'Live music', 'Yoga']

const ENJOYS = 'Enjoys '
const FREE = 'Free on '

export const isDislike = (item: string) => /^i (?:really )?(?:(?:don['’]?t|do not) (?:really )?(?:like|enjoy)|hate|dislike|can['’]?t stand) .+/i.test(item.trim())

export function interestBody(interest: string): string {
  if (isDislike(interest)) return interest.trim()
  // Our own words read better in a sentence. Someone else's may be a name.
  return ENJOYS + (INTERESTS.includes(interest) ? interest.charAt(0).toLowerCase() + interest.slice(1) : interest)
}
export function interestFrom(body: string): string {
  const words = body.startsWith(ENJOYS) ? body.slice(ENJOYS.length) : body
  return INTERESTS.find((known) => known.toLowerCase() === words.toLowerCase()) ?? words
}

export const slotBody = (label: string) => FREE + label.replace('Weekday', 'weekday')
export const slotFrom = (body: string): string | undefined => SLOTS.find(({ label }) => slotBody(label) === body)?.label

/** What the interests and times on the screen are called among the saved memories. */
export function chosenFrom(memories: Memory[]) {
  return {
    interests: memories.filter(({ category }) => category === 'interests').map(({ body }) => interestFrom(body)),
    times: memories.filter(({ category }) => category === 'availability').flatMap(({ body }) => slotFrom(body) ?? []),
  }
}

/** The smallest set of changes that makes the saved memories match what is on the screen. */
export function changesFor(memories: Memory[], wanted: { interests: string[]; times: string[] }) {
  const has = chosenFrom(memories)
  return {
    add: [
      ...wanted.interests.filter((item) => !has.interests.includes(item)).map((item) => ({ category: 'interests' as const, body: interestBody(item) })),
      ...wanted.times.filter((item) => !has.times.includes(item)).map((item) => ({ category: 'availability' as const, body: slotBody(item) })),
    ],
    remove: memories
      .filter(({ category, body }) => (category === 'interests' && !wanted.interests.includes(interestFrom(body))) || (category === 'availability' && slotFrom(body) !== undefined && !wanted.times.includes(slotFrom(body)!)))
      .map(({ id }) => id),
  }
}
