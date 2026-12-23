import type { Schemas } from '@/lib/api/client'

export type Plan = Schemas['Activity']
export type Answer = Plan['responses'][number]['response']
export type Feedback = 'great' | 'okay' | 'not_for_me' | 'did_not_happen'

export const answerOf = (plan: Plan, profile: string): Answer | undefined => plan.responses.find(({ profile_id }) => profile_id === profile)?.response

export type PlanStage =
  /** It is over and the member has not said how it went. */
  | 'review'
  /** Someone else suggested it and the member has not answered. */
  | 'answer'
  | 'confirmed'
  /** The member answered; others have not said yes yet. */
  | 'waiting'
  | 'over'
  | 'cancelled'

export function stageOf(plan: Plan, me: string, now: Date): PlanStage {
  if (plan.state === 'cancelled') return 'cancelled'
  const mine = answerOf(plan, me)
  if (plan.state === 'done' || new Date(plan.starts_at) <= now) {
    const took = mine === 'yes' || mine === 'maybe'
    return took && !plan.my_feedback && plan.state !== 'proposed' ? 'review' : 'over'
  }
  if (!mine) return 'answer'
  return plan.state === 'confirmed' ? 'confirmed' : 'waiting'
}

const urgency: PlanStage[] = ['answer', 'review', 'confirmed', 'waiting']

/** Plans that still matter, the one that needs the member most first, then the soonest. */
export function openPlans(plans: readonly Plan[], me: string, now: Date): { plan: Plan; stage: PlanStage }[] {
  return plans
    .map((plan) => ({ plan, stage: stageOf(plan, me, now) }))
    .filter(({ stage }) => urgency.includes(stage))
    .sort((a, b) => urgency.indexOf(a.stage) - urgency.indexOf(b.stage) || a.plan.starts_at.localeCompare(b.plan.starts_at))
}
