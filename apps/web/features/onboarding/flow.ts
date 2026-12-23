'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createContext, useContext } from 'react'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import type { Me, OnboardingStep } from '@/lib/me'
import type { ScreenId } from './steps'

type Flow = { me: Me; go: (screen: ScreenId) => void }
export const FlowContext = createContext<Flow | null>(null)
export const useFlow = () => useContext(FlowContext)!

/** Keeps what the server answered, so the next screen is chosen from saved state. */
export function useKeepMe() {
  const client = useQueryClient()
  return (me: Me) => client.setQueryData<Me>(keys.me, me)
}

export const finishStep = (step: OnboardingStep) => call(api.POST('/v1/me/onboarding', { body: { step } }))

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
