import { EmptyState, Page } from '@/components'

/** Placeholder. Owned by the discoveries task. */
export function DiscoveryScreen({ id }: { id: string }) {
  return (
    <Page title="Discovery">
      <EmptyState title="Not built yet"><span data-id={id}>This page is still being made.</span></EmptyState>
    </Page>
  )
}
