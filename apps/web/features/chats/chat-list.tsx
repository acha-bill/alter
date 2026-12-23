'use client'

import Link from 'next/link'
import { CountBadge, cx, Skeleton, TestMemberBadge } from '@/components'
import { PeoplePicture, PersonPicture } from '@/features/connections/person'
import { useNow } from '@/features/plans/use-now'
import { shortLabel } from '@/features/plans/when'
import { stillSending } from './messages'
import { useOutbox, type Conversation } from './use-chat'

export function ChatList({ chats, me, current, compact }: { chats: readonly Conversation[]; me: string; current?: string; compact?: boolean }) {
  return (
    <ul className={compact ? 'space-y-1' : 'space-y-2.5'}>
      {chats.map((chat) => <Row key={chat.id} chat={chat} me={me} current={chat.id === current} compact={compact} />)}
    </ul>
  )
}

function Row({ chat, me, current, compact }: { chat: Conversation; me: string; current: boolean; compact?: boolean }) {
  const now = useNow()
  const last = chat.last_message
  const { outgoing } = useOutbox(chat.id)
  const unsent = stillSending(outgoing, last ? [last] : []).some(({ state }) => state === 'failed')
  const from = last?.sender_id === me ? 'You: ' : chat.kind === 'group' && last ? `${chat.members.find(({ id }) => id === last.sender_id)?.first_name ?? 'Former member'}: ` : ''
  const only = chat.kind === 'direct' ? chat.members[0] : undefined
  return (
    <li>
      <Link
        href={`/chats/${chat.id}`}
        aria-current={current ? 'page' : undefined}
        className={cx(
          'flex items-center gap-4 rounded-lg transition-[background-color,transform] duration-200 ease-settle',
          compact ? 'px-3 py-2.5' : 'bg-paper p-3.5 shadow-clay ring-1 ring-ink/10 hover:bg-white active:scale-[0.99] sm:p-4',
          compact && (current ? 'bg-paper shadow-clay' : 'hover:bg-oat'),
        )}
      >
        {only ? <PersonPicture person={only} size={compact ? 46 : 58} /> : <PeoplePicture people={chat.members} size={compact ? 46 : 58} />}
        <span className="min-w-0 flex-1 leading-snug">
          <span className="flex items-baseline justify-between gap-3">
            <span className={cx('truncate font-bold', !compact && 'text-[1.125rem]')}>{chat.title}</span>
            {last && <time dateTime={last.created_at} className="shrink-0 text-[0.875rem] text-bark">{shortLabel(new Date(last.created_at), now)}</time>}
          </span>
          {only?.test_member && <TestMemberBadge className="my-0.5" />}
          <span className="mt-0.5 flex items-center justify-between gap-3">
            <span className={cx('truncate text-[0.9375rem]', unsent ? 'font-bold text-clay-600' : chat.unread ? 'font-bold text-ink' : 'text-bark')}>
              {unsent ? 'A message was not sent. Open to try again.' : last ? `${from}${last.body}` : chat.can_send ? 'Nobody has written yet. Say hello.' : 'No messages.'}
            </span>
            <CountBadge count={chat.unread} label="unread" className="shrink-0" />
          </span>
          {!chat.can_send && <span className="block text-[0.875rem] font-bold text-bark">Closed. You can still read it.</span>}
        </span>
      </Link>
    </li>
  )
}

export function ChatListSkeleton({ rows = 4 }: { rows?: number }) {
  return (
    <div className="space-y-2.5">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center gap-4 p-3.5"><Skeleton className="size-14 shrink-0 rounded-full" /><div className="flex-1 space-y-2"><Skeleton className="h-5 w-1/3" /><Skeleton className="h-4 w-3/4" /></div></div>
      ))}
    </div>
  )
}
