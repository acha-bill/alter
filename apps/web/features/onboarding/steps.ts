import type { Me, OnboardingStep } from '@/lib/me'

/** Every screen of onboarding, in order. Each belongs to one step of the contract. */
export const SCREENS = [
  { id: 'welcome', step: 'eligibility' },
  { id: 'you', step: 'eligibility' },
  { id: 'place', step: 'personality' },
  { id: 'check', step: 'personality' },
  { id: 'result', step: 'personality' },
  { id: 'personality', step: 'agent' },
  { id: 'look', step: 'agent' },
  { id: 'name', step: 'agent' },
  { id: 'about', step: 'about' },
  { id: 'privacy', step: 'privacy' },
  { id: 'intention', step: 'intention' },
] as const satisfies readonly { id: string; step: OnboardingStep }[]
export type ScreenId = (typeof SCREENS)[number]['id']

const STEPS: OnboardingStep[] = ['eligibility', 'personality', 'agent', 'about', 'privacy', 'intention', 'done']
type Progress = { me: Pick<Me, 'onboarding_step' | 'area_label' | 'has_location'>; hasResult: boolean }

/** Where someone who opens onboarding without an address belongs, from what the server has saved. */
export function currentScreen({ me, hasResult }: Progress): ScreenId {
  switch (me.onboarding_step) {
    case 'eligibility':
      return 'welcome'
    case 'personality':
      if (hasResult) return 'result'
      return 'check'
    case 'agent':
      return 'personality'
    case 'about':
    case 'privacy':
      return me.onboarding_step
    default:
      return 'intention'
  }
}

/**
 * The screen to show for the one in the address. Going back is always allowed; going
 * ahead of what the server has saved is not.
 */
export function resolveScreen(wanted: string | null, progress: Progress): ScreenId {
  const screen = SCREENS.find(({ id }) => id === wanted)
  if (!screen || STEPS.indexOf(screen.step) > STEPS.indexOf(progress.me.onboarding_step)) return currentScreen(progress)
  if (screen.id === 'result' && !progress.hasResult) return 'check'
  if (screen.id === 'welcome' && !['eligibility', 'personality'].includes(progress.me.onboarding_step)) return currentScreen(progress)
  return screen.id
}

export function previousScreen(id: ScreenId, step: OnboardingStep): ScreenId | null {
  if (id === 'check') return 'you'
  if (id === 'place') return step === 'personality' ? 'check' : step === 'intention' ? 'intention' : 'about'
  if (id === 'about') return 'personality'
  if (id === 'intention') return 'about'
  const index = SCREENS.findIndex((screen) => screen.id === id)
  const before = SCREENS[index - 1]?.id ?? null
  return before === 'welcome' && !['eligibility', 'personality'].includes(step) ? null : before
}
