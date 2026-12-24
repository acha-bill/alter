import type { OnboardingStep } from '@/lib/me'

const access = {
  welcome: 'eligibility', you: 'eligibility', about: 'about', place: 'about',
  criteria: 'criteria', voice: 'voice', look: 'agent', name: 'agent',
  privacy: 'privacy', intention: 'intention',
} as const satisfies Record<string, OnboardingStep>
export type ScreenId = keyof typeof access
const steps: OnboardingStep[] = ['eligibility', 'about', 'criteria', 'voice', 'agent', 'privacy', 'intention', 'done']

export function currentScreen(step: OnboardingStep): ScreenId {
  switch (step) {
    case 'eligibility': return 'welcome'
    case 'agent': return 'look'
    case 'privacy':
    case 'done': return 'intention'
    default: return step
  }
}

// Old check/result URLs land at the member's current checkpoint.
export function resolveScreen(wanted: string | null, step: OnboardingStep, skipping: boolean): ScreenId {
  const id = wanted && Object.hasOwn(access, wanted) ? wanted as ScreenId : currentScreen(step)
  const screen = steps.indexOf(access[id]) > steps.indexOf(step) ? currentScreen(step) : id
  if (skipping && (screen === 'criteria' || screen === 'voice')) return steps.indexOf(step) >= steps.indexOf('agent') ? 'look' : 'about'
  return screen
}

export function previousScreen(id: ScreenId, skipping: boolean, step: OnboardingStep): ScreenId | null {
  switch (id) {
    case 'welcome': return null
    case 'you': return 'welcome'
    case 'about': return 'you'
    case 'criteria': return 'about'
    case 'voice': return 'criteria'
    case 'look': return skipping ? 'about' : 'voice'
    case 'name': return 'look'
    case 'place': return step === 'intention' ? 'intention' : 'about'
    case 'privacy': return 'intention'
    case 'intention': return 'name'
  }
}

export const phases: Record<ScreenId, number> = {
  welcome: 1, you: 2, about: 2, place: 2, criteria: 3, voice: 4, look: 5, name: 5, privacy: 6, intention: 6,
}
