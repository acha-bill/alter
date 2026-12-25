'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'
import { orNull, type Catalog } from '@/features/agent/data'
import { startingLook } from '@/features/agent/look'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import type { Me, OnboardingStep } from '@/lib/me'
import type { Invite } from '@/features/links/api'
import type { Draft } from './intention'
import type { ScreenId } from './steps'

type Flow = {
  me: Me
  goal?: Draft
  writeGoal: (goal: Draft | null) => void
  go: (screen: ScreenId) => void
  /** The shared goal they came for, while its owner's agent can still be reached. */
  invite?: Invite | null
  /** Whose shared goal ended before they got here. */
  ended?: string
}
export const FlowContext = createContext<Flow | null>(null)
export const useFlow = () => useContext(FlowContext)!

/** Keeps what the server answered, so the next screen is chosen from saved state. */
export function useKeepMe() {
  const client = useQueryClient()
  return (me: Me) => client.setQueryData<Me>(keys.me, me)
}

export const finishStep = (step: OnboardingStep, skip = false) =>
  call(api.POST('/v1/me/onboarding', { body: { step, ...(skip && { skip_intention: true }) } }))

/** Marks a step complete, then moves on. Safe to repeat, also from a screen visited again. */
export function useFinish(step: OnboardingStep, to: ScreenId, before?: () => Promise<unknown>) {
  const { go } = useFlow()
  const keep = useKeepMe()
  return useMutation({
    mutationFn: async () => {
      await before?.()
      return finishStep(step)
    },
    onSuccess: (me) => {
      keep(me)
      go(to)
    },
  })
}

/**
 * The agent has a good default, so nobody has to choose a look or a name to go on. Pip is
 * ready at once and can be changed from the plan. Compatibility comes next, or the plan
 * itself when there is no goal yet. Each call is safe to repeat after a lost answer.
 */
export function useReadyAgent() {
  const client = useQueryClient()
  return async (goal: boolean) => {
    await finishStep('criteria')
    const catalog = client.getQueryData<Catalog>(keys.catalog) ?? await call(api.GET('/v1/catalog'))
    const mine = await orNull(call(api.GET('/v1/agent')))
    const { avatar_id, accent, accessory, personality_id } = startingLook('warm_encourager', catalog)
    client.setQueryData(keys.agent, mine ?? await call(api.PUT('/v1/agent', { body: { name: 'Pip', avatar_id, accent, accessory, personality_id } })))
    const me = await finishStep('agent')
    return goal ? me : finishStep('privacy')
  }
}
