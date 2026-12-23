import type { OnboardingStep } from '@/lib/me'

/** Where a member has to be instead of `path`, or null when they may stay. */
export function redirectFor(path: string, step: OnboardingStep): string | null {
  const onboarding = path === '/onboarding' || path.startsWith('/onboarding/')
  if (step !== 'done') return onboarding ? null : '/onboarding'
  return onboarding ? '/world' : null
}
