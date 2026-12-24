import type { OnboardingStep } from '@/lib/me'

const access = {
  you: 'eligibility', about: 'about', place: 'about', criteria: 'criteria',
  look: 'agent', name: 'agent', privacy: 'privacy', intention: 'intention',
} as const satisfies Record<string, OnboardingStep>
export type ScreenId = keyof typeof access
const steps: OnboardingStep[] = ['eligibility', 'about', 'criteria', 'agent', 'privacy', 'intention', 'done']

export function currentScreen(step: OnboardingStep): ScreenId {
  switch (step) {
    case 'eligibility': return 'you'
    case 'agent': return 'look'
    case 'privacy':
    case 'done': return 'intention'
    default: return step
  }
}

// Old tone links reopen the same intent, subject to the saved checkpoint.
export function resolveScreen(wanted: string | null, step: OnboardingStep): ScreenId {
  if (wanted === 'voice') wanted = 'criteria'
  const id = wanted && Object.hasOwn(access, wanted) ? wanted as ScreenId : currentScreen(step)
  return steps.indexOf(access[id]) > steps.indexOf(step) ? currentScreen(step) : id
}

export function previousScreen(id: ScreenId, step: OnboardingStep): ScreenId | null {
  switch (id) {
    case 'you': return null
    case 'about': return 'you'
    case 'criteria': return 'about'
    case 'look': return 'criteria'
    case 'name': return 'look'
    case 'place': return step === 'intention' ? 'intention' : 'about'
    case 'privacy': return 'intention'
    case 'intention': return 'name'
  }
}

export const phases: Record<ScreenId, number> = {
  you: 1, about: 1, place: 1, criteria: 2, look: 3, name: 3, privacy: 4, intention: 4,
}
