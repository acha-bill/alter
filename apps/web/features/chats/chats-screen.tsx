'use client'

import { useRouter, useSearchParams } from 'next/navigation'
import { ButtonLink, EmptyState, ErrorState, Loading, Page, Tabs } from '@/components'
import { PeopleList } from '@/features/connections/people-list'
import { GroupList } from '@/features/groups/group-list'
import { useGroups } from '@/features/groups/use-groups'
import { useMe } from '@/lib/me'
import { ChatList, ChatListSkeleton } from './chat-list'
import { useConversations } from './use-chat'

const views = ['chats', 'groups', 'people'] as const
type View = (typeof views)[number]

export function ChatsScreen() {
  const router = useRouter()
  const asked = useSearchParams().get('view')
  const view: View = views.find((name) => name === asked) ?? 'chats'
  const invitations = useGroups().data?.filter((group) => group.my_state === 'invited').length
  return (
    <Page title="Chats" intro="Everyone here said yes to meeting you. Writing to people you have met is always free.">
      <Tabs<View>
        label="Messages, groups and people"
        value={view}
        onChange={(next) => router.replace(next === 'chats' ? '/chats' : `/chats?view=${next}`, { scroll: false })}
        tabs={[
          { value: 'chats', label: 'Messages', panel: <Messages /> },
          { value: 'groups', label: 'Groups', count: invitations, panel: <GroupList /> },
          { value: 'people', label: 'People', panel: <PeopleList /> },
        ]}
      />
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
