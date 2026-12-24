import type { Schemas } from '@/lib/api/client'
import type { IntentionInput } from './api'

export type MatchQuestion = Schemas['MatchQuestion']
export type Approach = Pick<IntentionInput, 'match_questions' | 'priority'>

export function approachFor(draft: IntentionInput): Required<Approach> {
  return {
    match_questions: draft.match_questions ?? [],
    priority: draft.priority ?? 2,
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

export const newQuestion = (question = ''): MatchQuestion => ({ question, answer: '', acceptable: [], required: false, ask: false })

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

export function needsReview(value: Approach) {
  const questions = value.match_questions ?? []
  return questions.some(q => questionError(q, questions))
}

export function cleanApproach(draft: IntentionInput): Required<Approach> {
  const approach = approachFor(draft)
  return { ...approach, match_questions: approach.match_questions.map(q => ({
    ...q, ask: !q.accept_any && q.ask, question: q.question.trim(), answer: q.answer.trim(), acceptable: q.acceptable.map(a => a.trim()).filter(Boolean),
  })) }
}
