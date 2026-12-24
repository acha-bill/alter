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

export function questionError(item: MatchQuestion, questions: MatchQuestion[], onboarding = false) {
  const key = (s: string) => s.trim().replace(/\s+/g, ' ').toLowerCase()
  if (!item.question.trim()) return 'Write a question or remove it.'
  if (questions.filter(q => key(q.question) === key(item.question)).length > 1) return 'Use each question only once.'
  const answers = item.acceptable.map(key).filter(Boolean)
  if (new Set(answers).size !== answers.length) return 'Use each answer only once.'
  if (item.required && !answers.length) return 'Add an answer you’d accept or choose Preferred.'
  if (!item.answer.trim() && !answers.length) {
    if (onboarding) return 'Add your answer or choose what you’d accept.'
    if (!item.ask) return 'Add your answer, choose what works for you or allow a follow-up.'
  }
}

export function needsReview(value: Approach, onboarding = false) {
  const questions = value.match_questions ?? []
  return questions.some(q => questionError(q, questions, onboarding))
}

export function cleanApproach(draft: IntentionInput): Required<Approach> {
  const approach = approachFor(draft)
  return { ...approach, match_questions: approach.match_questions.map(q => ({
    ...q, question: q.question.trim(), answer: q.answer.trim(), acceptable: q.acceptable.map(a => a.trim()).filter(Boolean),
  })) }
}
