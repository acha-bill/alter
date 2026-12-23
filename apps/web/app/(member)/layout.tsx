import type { ReactNode } from 'react'
import { AppShell } from '@/features/shell/app-shell'
import { MemberGuard } from '@/features/shell/member-guard'
import { RealtimeProvider } from '@/lib/realtime/provider'

export default function MemberLayout({ children }: { children: ReactNode }) {
  return (
    <MemberGuard>
      <RealtimeProvider>
        <AppShell>{children}</AppShell>
      </RealtimeProvider>
    </MemberGuard>
  )
}
