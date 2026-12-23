import type { Schemas } from '@/lib/api/client'

export type Memory = Schemas['Memory']
export type Visibility = Schemas['Visibility']
export type MemoryCategory = Schemas['MemoryCategory']

type Level = {
  value: Visibility
  label: string
  /** What it means, in one line. */
  means: string
  /** What another person's agent hears when it asks about this. */
  heard: (fact: string, you: string) => string
  /** What it changes about who is found. */
  effect: string
}

/** From the most open to the most closed. */
export const LEVELS: Level[] = [
  {
    value: 'shareable', label: 'Shareable', means: 'Your agent may say this to other agents when it helps.',
    heard: (fact) => `Yes. “${fact}”`,
    effect: 'Also used to work out who suits you.',
  },
  {
    value: 'ask', label: 'Ask me first', means: 'Your agent asks you each time, and shares it only if you say yes.',
    heard: (_, you) => `I need to ask ${you} first.`,
    effect: 'You see exactly what would be shared, and with whom, before you decide.',
  },
  {
    value: 'matching', label: 'Used for matching', means: 'Helps your agent choose people. Never said to anyone.',
    heard: () => 'I can’t tell you that.',
    effect: 'Your agent still uses it quietly to work out who suits you.',
  },
  {
    value: 'private', label: 'Private', means: 'Stays between you and your agent.',
    heard: () => 'I can’t tell you that.',
    effect: 'Not used to choose people either. Your agent only uses it when it talks to you.',
  },
]

/** Offered where memories are managed, for something the agent should know but leave alone. */
export const RESTRICTED: Level = {
  value: 'restricted', label: 'Off limits', means: 'Kept in your list, but your agent leaves it out of everything it does for you.',
  heard: () => 'I can’t tell you that.',
  effect: 'No exception for a kind of search can open it up.',
}

/** The API always sends one; its type says it may not. */
export const visibilityOf = ({ visibility }: Memory): Visibility => visibility ?? 'private'
export const levelOf = (value: Visibility): Level => LEVELS.find((level) => level.value === value) ?? RESTRICTED

type Kind = { id: MemoryCategory; label: string; about: string; asks: string }

/** In the order a person would describe themselves. */
export const KINDS: Kind[] = [
  { id: 'interests', label: 'Interests', about: 'What you enjoy', asks: 'What does your person enjoy?' },
  { id: 'availability', label: 'When you are free', about: 'Days and times', asks: 'When is your person free?' },
  { id: 'identity', label: 'Who and where you are', about: 'Your area and basic details', asks: 'Where does your person live?' },
  { id: 'background', label: 'Background', about: 'Work, study and languages', asks: 'What is your person’s background?' },
  { id: 'personality', label: 'Personality', about: 'How you tend to be with people', asks: 'What is your person like?' },
  { id: 'preferences', label: 'Preferences', about: 'What suits you', asks: 'What does your person prefer?' },
  { id: 'objectives', label: 'Goals', about: 'What you are working towards', asks: 'What is your person hoping to do?' },
  { id: 'relationships', label: 'People you know', about: 'Friends, family and colleagues', asks: 'Who does your person already know?' },
  { id: 'experiences', label: 'Experiences', about: 'Things you have done', asks: 'What has your person done before?' },
  { id: 'boundaries', label: 'Limits', about: 'What you do not want', asks: 'Is there anything your person avoids?' },
  { id: 'feedback', label: 'Feedback', about: 'What worked and what did not', asks: 'What did your person think of earlier matches?' },
]
export const kindOf = (id: MemoryCategory): Kind => KINDS.find((kind) => kind.id === id) ?? { id, label: id, about: '', asks: 'What can you tell me about your person?' }

export const SLOTS = [
  { value: 'weekday_morning', label: 'Weekday mornings' },
  { value: 'weekday_afternoon', label: 'Weekday afternoons' },
  { value: 'weekday_evening', label: 'Weekday evenings' },
  { value: 'sat_morning', label: 'Saturday mornings' },
  { value: 'sat_afternoon', label: 'Saturday afternoons' },
  { value: 'sat_evening', label: 'Saturday evenings' },
  { value: 'sun_morning', label: 'Sunday mornings' },
  { value: 'sun_afternoon', label: 'Sunday afternoons' },
  { value: 'sun_evening', label: 'Sunday evenings' },
] as const satisfies readonly { value: Schemas['AvailabilitySlot']; label: string }[]
export const slotLabel = (slot: string) => SLOTS.find(({ value }) => value === slot)?.label ?? slot

const DAYS = [
  { id: 'weekday', each: 'Weekday', all: 'Weekdays' },
  { id: 'weekend', each: 'Weekend', all: 'Weekends' },
  { id: 'sat', each: 'Saturday', all: 'Saturdays' },
  { id: 'sun', each: 'Sunday', all: 'Sundays' },
]
const PARTS = ['morning', 'afternoon', 'evening']

/** Times in as few words as they need: "Weekday evenings and weekends". */
export function timesText(slots: readonly string[]): string {
  if (!slots.length || SLOTS.every(({ value }) => slots.includes(value))) return 'Any time'
  const on = (day: string) => PARTS.filter((part) => slots.includes(`${day}_${part}`))
  const sat = on('sat')
  const same = sat.length > 0 && sat.join() === on('sun').join()
  const words = DAYS.flatMap(({ id, each, all }) => {
    if (id === 'weekend' ? !same : id !== 'weekday' && same) return []
    const parts = on(id === 'weekend' ? 'sat' : id)
    return parts.length === PARTS.length ? [all] : parts.map((part) => `${each} ${part}s`)
  })
  return sentence(words.map((word, index) => (index && word.startsWith('Week') ? word.toLowerCase() : word)))
}

/** "a, b and c" */
export function sentence(items: string[]): string {
  return items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`
}
