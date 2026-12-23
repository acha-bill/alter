import { EmptyState, Page } from '@/components'

/** Placeholder. Owned by the groups task. */
export function GroupScreen({ id }: { id: string }) {
  return (
    <Page title="Group">
      <EmptyState title="Not built yet"><span data-id={id}>This page is still being made.</span></EmptyState>
    </Page>
  )
}
