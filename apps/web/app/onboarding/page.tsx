import type { Metadata } from 'next'
import { OnboardingScreen } from '@/features/onboarding/onboarding-screen'

export const metadata: Metadata = { title: 'Meet your agent' }

export default function Page() {
  return <OnboardingScreen />
}
