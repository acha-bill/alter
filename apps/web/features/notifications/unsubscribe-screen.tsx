import { EmptyState, Page } from '@/components'

/** Placeholder. Owned by the notifications task. */
export function UnsubscribeScreen({ token }: { token: string }) {
  return (
    <Page title="Stop emails">
      <EmptyState title="Not built yet"><span data-token={token}>This page is still being made.</span></EmptyState>
    </Page>
  )
}
