import { EmptyState, Page } from '@/components'

/** Placeholder. Owned by the settings task. */
export function SettingsSectionScreen({ section }: { section: string }) {
  return (
    <Page title="Settings">
      <EmptyState title="Not built yet"><span data-section={section}>This page is still being made.</span></EmptyState>
    </Page>
  )
}
