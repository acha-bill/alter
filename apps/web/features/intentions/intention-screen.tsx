import { EmptyState, Page } from '@/components'

/** Placeholder. Owned by the intentions task. */
export function IntentionScreen({ id }: { id: string }) {
  return (
    <Page title="Intention">
      <EmptyState title="Not built yet"><span data-id={id}>This page is still being made.</span></EmptyState>
    </Page>
  )
}
