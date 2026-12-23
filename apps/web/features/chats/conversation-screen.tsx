import { EmptyState, Page } from '@/components'

/** Placeholder. Owned by the chats task. */
export function ConversationScreen({ id }: { id: string }) {
  return (
    <Page title="Conversation">
      <EmptyState title="Not built yet"><span data-id={id}>This page is still being made.</span></EmptyState>
    </Page>
  )
}
