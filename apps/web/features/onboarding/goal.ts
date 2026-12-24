import { api, call } from '@/lib/api/client'
import { cleanApproach } from '@/features/intentions/approach'
import type { Draft } from './intention'

// Drafts are private and do not use an active intention slot. The same ID is
// patched after each completed screen, including retries after a lost step.
export async function saveGoal(goal: Draft): Promise<Draft> {
  if (!goal.draft?.category || !goal.draft.objective) return goal
  const body = { ...goal.draft, ...cleanApproach(goal.draft) }
  const saved = goal.id
    ? await call(api.PATCH('/v1/intentions/{id}', { params: { path: { id: goal.id } }, body }))
    : await call(api.POST('/v1/intentions', { body }))
  return { ...goal, draft: body, id: saved.id }
}
