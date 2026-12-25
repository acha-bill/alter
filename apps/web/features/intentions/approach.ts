import type { Schemas } from '@/lib/api/client'
import type { IntentionInput } from './api'

export type MatchQuestion = Schemas['MatchQuestion']
export type Approach = Pick<IntentionInput, 'match_questions'>

export function approachFor(draft: IntentionInput): Required<Approach> {
  return {
    match_questions: draft.match_questions ?? [],
  }
}

type Idea = [string, ...string[]]
const cadence: Idea = ['How often would you like to meet?', 'Weekly', 'Every two weeks', 'Monthly', 'Occasionally']
const hours: Idea = ['How much time can you commit each week?', 'Under 5 hours', '5–10 hours', 'Over 10 hours']
const ideas: Record<string, Idea[]> = {
  friendship: [['How do you like to spend time with friends?', 'One on one', 'Small groups', 'Big gatherings'], cadence],
  dating: [['What kind of relationship are you looking for?', 'Casual', 'Open to either', 'Long-term'], ['What sounds like a good first date?', 'A walk', 'A café', 'An activity']],
  sports: [['What pace of play do you enjoy?', 'Casual', 'Competitive', 'Both'], cadence],
  entrepreneurship: [hours, ['Which part of the business would you lead?', 'Sales', 'Engineering', 'Product', 'Operations']],
  professional_networking: [['What would you like to exchange?', 'Advice', 'Referrals', 'Project ideas'], cadence],
  mentorship: [['What kind of support would you like to exchange?', 'Feedback', 'Career advice', 'Hands-on practice'], cadence],
  travel: [['How do you like to travel?', 'Planned itinerary', 'Flexible plans', 'Spontaneous trips'], ['What pace do you enjoy on a trip?', 'Relaxed', 'Busy']],
  entertainment: [['What kind of outing do you enjoy?', 'Film', 'Live music', 'Theatre', 'Comedy'], cadence],
  community: [['What kind of gathering do you enjoy?', 'Small groups', 'Public events', 'Workshops'], cadence],
  learning: [['How do you prefer to learn?', 'Conversation', 'Exercises', 'Projects'], cadence],
  parenthood: [['What kind of meetup would you enjoy?', 'Walks', 'Playgroups', 'Parent chats'], cadence],
  creative_collaboration: [['What would you like to work on?', 'A short project', 'An ongoing collaboration'], hours],
  fitness: [['What pace of training suits you?', 'Gentle', 'Moderate', 'Intense'], cadence],
  volunteering: [['What kind of commitment works for you?', 'One event', 'Regular shifts'], hours],
  shared_activities: [['How do you like to meet?', 'One on one', 'In a group'], cadence],
  general: [cadence, hours],
}

export function suggestions(category?: string): Idea[] {
  return ideas[category ?? ''] ?? ideas.general!
}

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()
const capital = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)

/**
 * The answers to tap for a question, read from its wording alone. Both people are offered the same ones, because
 * answers are compared word for word. Nothing here comes from what either of them answered.
 * An open question has none and is answered in words.
 */
export function answersFor(question: string): string[] {
  const known = Object.values(ideas).flat().find(([idea]) => same(idea, question))
  if (known) return known.slice(1)
  const text = question.trim().replace(/[\s?!.]+$/, '')
  if (/^how often\b/i.test(text)) return ['Often', 'Sometimes', 'Rarely', 'Never']
  if (/^how (?!much\b|many\b|long\b|far\b|old\b|tall\b|soon\b|close\b)\S+ (?:are|is) \S/i.test(text)) return ['Very', 'Somewhat', 'Not at all']
  const listed = /^(?:do|would) you (?:prefer|rather)(?: to)? (.+)$/i.exec(text) ?? /^are you (?:more (?:of )?)?(.+)$/i.exec(text)
  const either = listed?.[1]!.split(/\s*,\s*(?:or\s+)?|\s+or\s+/i).filter(Boolean).map(capital) ?? []
  // “Are you free on weekends or not?” is still a yes or a no, and so is anything too long to be an answer.
  if (either.length > 1 && either.length <= 5 && / or /i.test(text) && either.every(part => part.split(/\s+/).length <= 4 && !/^not?\b/i.test(part))) return either
  return /^(?:do|does|did|are|is|was|were|have|has|had|can|could|will|would|should) \S/i.test(text) ? ['Yes', 'No'] : []
}

export const newQuestion = (question = ''): MatchQuestion => ({ question, answer: '', acceptable: [], required: false, ask: true })

// Keep this in sync with match.Question.AnswerKnown. An unknown answer
// cannot be compared with the other person's preferences.
function knownAnswer(answer: string) {
  const text = answer.trim().toLowerCase().replace(/\s+/g, ' ').replace(/[?.!]+$/, '').trim().replaceAll('’', "'")
  return !!text && !['unknown', 'not sure', "i don't know", 'prefer not to say', 'prefer not to answer',
    'rather not say', "i'd rather not say", 'decline to answer'].includes(text)
}

export function questionError(item: MatchQuestion, questions: MatchQuestion[]) {
  const key = (s: string) => s.trim().replace(/\s+/g, ' ').toLowerCase()
  if (!item.question.trim()) return 'Write a question or remove it.'
  if (questions.filter(q => key(q.question) === key(item.question)).length > 1) return 'Use each question only once.'
  const answers = item.acceptable.map(key).filter(Boolean)
  // A saved private reply may also be a refusal. Only check answer quality
  // when the member turns it into their own criterion.
  if (item.answer_only) {
    if (item.required || item.ask || item.accept_any || answers.length) return 'Set match preferences to use this as a criterion.'
    return
  }
  if (!knownAnswer(item.answer)) return 'Give your answer or remove this question.'
  if (item.accept_any) {
    if (item.required || answers.length) return 'Choose specific answers or accept any answer.'
    return
  }
  if (!answers.length) return 'Choose an answer you’d accept or select “Any answer is fine”.'
  if (new Set(answers).size !== answers.length) return 'Use each answer only once.'
}

/** A question is there to be asked. Some were saved when members could keep one to themselves, and those stay that way until they say otherwise. */
export const keptPrivate = (item: MatchQuestion) => !item.ask && !item.accept_any && !item.answer_only

export const ASKS = 'I’ll ask this before I introduce you to anyone, unless I already know their answer. Your answers stay private.'

/** What the strict choice decides. It never decides whether the question is asked. */
export const matchNote = (must: boolean) => must
  ? 'I ask either way. If their answer doesn’t match, or they skip it, I won’t introduce you.'
  : 'I ask either way. If their answer doesn’t match, I can still introduce you.'
export const ANY_NOTE = 'I still ask. Their answer won’t rule anyone out.'

/** What the agent says beside an open question. */
export const questionPrompt = (item?: MatchQuestion) => item?.ask || item?.accept_any
  ? ASKS
  : 'Tell me your answer and what you’d accept. I’ll check both privately.'

export function needsReview(value: Approach) {
  const questions = value.match_questions ?? []
  return questions.some(q => questionError(q, questions))
}

export function cleanApproach(draft: IntentionInput): Required<Approach> {
  const approach = approachFor(draft)
  return { ...approach, match_questions: approach.match_questions.map(q => ({
    ...q, ask: q.ask || !!q.accept_any, question: q.question.trim(), answer: q.answer.trim(), acceptable: q.acceptable.map(a => a.trim()).filter(Boolean),
  })) }
}
