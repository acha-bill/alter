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

/** A free time saved with a tap in an earlier version, or said in the same words. */
export const slotFrom = (body: string): string | undefined => SLOTS.find(({ label }) => FREE + label.replace('Weekday', 'weekday') === body)?.label

/** What the interests on the screen are called among the saved memories. */
export const chosenFrom = (memories: Memory[]) => ({
  interests: memories.filter(({ category }) => category === 'interests').map(({ body }) => interestFrom(body)),
})

/** The smallest set of changes that makes the saved interests match what is on the screen. Nothing else is touched. */
export function changesFor(memories: Memory[], wanted: { interests: string[] }) {
  const has = chosenFrom(memories).interests
  return {
    add: wanted.interests.filter((item) => !has.includes(item)).map((item) => ({ category: 'interests' as const, body: interestBody(item) })),
    remove: memories.filter(({ category, body }) => category === 'interests' && !wanted.interests.includes(interestFrom(body))).map(({ id }) => id),
  }
}
