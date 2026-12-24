import { api, call } from '@/lib/api/client'
import type { IntentionInput } from '@/features/intentions/api'
import { cleanApproach } from '@/features/intentions/approach'
import type { Draft } from './intention'

/** Only what the member's words decide. The rest of a saved search is bookkeeping. */
export function editable({ category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, recurrence, autonomy, expires_at, match_questions }: IntentionInput): IntentionInput {
  return { category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, recurrence, autonomy, expires_at, match_questions }
}

// Drafts are private and do not use an active intention slot. The same ID is
// patched after each completed screen, including retries after a lost step.
export async function saveGoal(goal: Draft): Promise<Draft> {
  if (!goal.draft?.category || !goal.draft.objective) return goal
  const body = { ...editable(goal.draft), ...cleanApproach(goal.draft) }
  // The parser returns a complete plan but omits empty fields. PATCH would
  // otherwise leave the old goal's terms and constraints on the saved draft.
  const saved = goal.id
    ? await call(api.PATCH('/v1/intentions/{id}', { params: { path: { id: goal.id } }, body: {
      ...body, description: body.description ?? '', topics: body.topics ?? [],
      mode: body.mode ?? 'one_to_one', group_size: body.group_size ?? null, level: body.level ?? null,
      remote_ok: body.remote_ok ?? false, max_distance_km: body.max_distance_km ?? 25,
      availability: body.availability ?? [], requirements: body.requirements ?? [],
      preferences: body.preferences ?? [], exclusions: body.exclusions ?? [],
      autonomy: body.autonomy ?? null, expires_at: body.expires_at ?? null, recurrence: body.recurrence ?? 'one_time',
    } }))
    : await call(api.POST('/v1/intentions', { body }))
  return { ...goal, draft: body, id: saved.id }
}

// Only ordinary search details go to the parser. A change of category starts
// a new set of criteria, including a fresh decision about every follow-up.
export async function parseGoal(state: Draft, text: string, refining: boolean): Promise<Draft> {
  const previous = state.draft
  const prior = refining && previous
    ? { ...editable(previous), match_questions: undefined }
    : state.category ? { category: state.category } : undefined
  const { draft, question, understood } = await call(api.POST('/v1/intentions/parse', {
    body: { text, ...(prior && { draft: prior }) },
  }))
  const same = previous && previous.category === draft.category
  return {
    id: state.id, text: refining ? draft.objective || state.text : text,
    category: draft.category, part: 'review', question, understood,
    draft: {
      ...editable(draft),
      match_questions: same ? previous.match_questions ?? [] : [],
    },
  }
}
