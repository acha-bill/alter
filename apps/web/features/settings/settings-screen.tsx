import { EmptyState, Page } from '@/components'
import { SignOutButton } from '@/features/auth/sign-out'

/** Placeholder. Owned by the settings task. */
export function SettingsScreen() {
  return (
    <Page title="Settings">
      <EmptyState title="Not built yet">This is where you will manage your details and privacy.</EmptyState>
      <div className="flex justify-center"><SignOutButton /></div>
    </Page>
  )
}
