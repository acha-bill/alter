import type { ReactNode } from 'react'
import { OfflineBar } from '@/components'
import { MemberGuard } from '@/features/shell/member-guard'

/** No navigation here: until onboarding is done there is nowhere else to go. */
export default function OnboardingLayout({ children }: { children: ReactNode }) {
  return (
    <MemberGuard>
      <OfflineBar />
      {children}
    </MemberGuard>
  )
}
