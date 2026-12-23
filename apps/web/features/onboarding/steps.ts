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
export const STEP_NAMES = ['You', 'Personality', 'Your agent', 'About you', 'Privacy', 'First search']

const stepOf = (id: ScreenId) => SCREENS.find((screen) => screen.id === id)!.step
export const stepNumber = (id: ScreenId) => STEPS.indexOf(stepOf(id)) + 1

type Progress = { me: Pick<Me, 'onboarding_step' | 'area_label' | 'has_location'>; hasResult: boolean; placeSkipped: boolean }

/** Where someone who opens onboarding without an address belongs, from what the server has saved. */
export function currentScreen({ me, hasResult, placeSkipped }: Progress): ScreenId {
  switch (me.onboarding_step) {
    case 'eligibility':
      return 'welcome'
    case 'personality':
      if (hasResult) return 'result'
      return me.area_label || me.has_location || placeSkipped ? 'check' : 'place'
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
  // Age is confirmed once, so the welcome has nothing left to do.
  if (screen.id === 'welcome' && progress.me.onboarding_step !== 'eligibility') return 'you'
  return screen.id
}

export function previousScreen(id: ScreenId, step: OnboardingStep): ScreenId | null {
  const index = SCREENS.findIndex((screen) => screen.id === id)
  const before = SCREENS[index - 1]?.id ?? null
  return before === 'welcome' && step !== 'eligibility' ? null : before
}
