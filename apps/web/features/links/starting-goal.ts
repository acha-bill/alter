import type { Draft } from '@/features/onboarding/intention'
import type { Invite } from './api'

/** The same goal as the owner's, seen from the visitor's side and ready to edit. */
export function startingGoal({ draft }: Invite, id?: string): Draft {
  const { category, objective, topics, remote_ok, preferences } = draft
  return { part: 'describe', id, text: objective, draft: { category, objective, topics, remote_ok, preferences, match_questions: [] } }
}

/** Agents have nothing to compare across two kinds of goal, so a changed goal is the member's own. */
export const answers = (invite: Invite | null | undefined, category?: string) => !!invite && !!category && invite.category === category
