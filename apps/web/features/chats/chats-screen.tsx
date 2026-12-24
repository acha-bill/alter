'use client'

import { ButtonLink, EmptyState, ErrorState, Loading, Page } from '@/components'
import { useMe } from '@/lib/me'
import { ChatList, ChatListSkeleton } from './chat-list'
import { useConversations } from './use-chat'

export function ChatsScreen() {
  return (
    <Page title="Chats">
      <h2 className="display mb-4 text-[1.5rem]">Messages</h2>
      <Messages />
    </Page>
  )
}

function Messages() {
  const { data: me } = useMe()
  const chats = useConversations()
  if (chats.data && me) {
    if (chats.data.length) return <ChatList chats={chats.data} me={me.id} />
    return (
      <EmptyState spot="no-chats" title="No chats yet" action={<ButtonLink href="/discoveries" variant="secondary">See who your agent has found</ButtonLink>}>
        A chat opens when you and someone else have both said yes to an introduction. Until then, nobody can write to you.
      </EmptyState>
    )
  }
  if (chats.isError) return <ErrorState error={chats.error} onRetry={() => void chats.refetch()} />
  return <Loading label="Loading your chats"><ChatListSkeleton /></Loading>
}
