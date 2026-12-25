import type { OnboardingStep } from '@/lib/me'

/** Four screens in a row. The others are optional detours from the plan. */
const access = {
  you: 'eligibility', criteria: 'criteria', match: 'privacy', intention: 'intention',
  look: 'intention', about: 'intention', place: 'intention', privacy: 'intention',
} as const satisfies Record<string, OnboardingStep>
export type ScreenId = keyof typeof access
const steps: OnboardingStep[] = ['eligibility', 'about', 'criteria', 'agent', 'privacy', 'intention', 'done']

/** The server keeps more checkpoints than there are screens, so a screen can cover several. */
export function currentScreen(step: OnboardingStep): ScreenId {
  switch (step) {
    case 'eligibility':
    case 'about': return 'you'
    case 'criteria':
    case 'agent': return 'criteria'
    case 'privacy': return 'match'
    default: return 'intention'
  }
}

// Old links reopen the same goal, subject to the saved checkpoint.
export function resolveScreen(wanted: string | null, step: OnboardingStep): ScreenId {
  if (wanted === 'voice') wanted = 'criteria'
  if (wanted === 'name') wanted = 'look'
  const id = wanted && Object.hasOwn(access, wanted) ? wanted as ScreenId : currentScreen(step)
  return steps.indexOf(access[id]) > steps.indexOf(step) ? currentScreen(step) : id
}

export function previousScreen(id: ScreenId): ScreenId | null {
  switch (id) {
    case 'you': return null
    case 'criteria': return 'you'
    case 'match': return 'criteria'
    case 'intention': return 'match'
    default: return 'intention'
  }
}

export const phaseNames = ['You', 'Who to meet', 'Compatibility', 'Your plan'] as const
export const phases: Record<ScreenId, number> = {
  you: 1, criteria: 2, match: 3, intention: 4, look: 4, about: 4, place: 4, privacy: 4,
}
