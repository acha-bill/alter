'use client'

import { useQuery } from '@tanstack/react-query'
import { api, call, type Schemas } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import { useSession } from '@/lib/auth/session'

export type Me = Schemas['Me']
export type OnboardingStep = Schemas['OnboardingStep']

/** The signed-in member, their next onboarding step and their unread counts. */
export function useMe() {
  const { status } = useSession()
  return useQuery({
    queryKey: keys.me,
    queryFn: ({ signal }) => call(api.GET('/v1/me', { signal })),
    enabled: status === 'signed_in',
  })
}
