'use client'

import { useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useEffect, useRef, useState } from 'react'
import { Avatar, ButtonLink, cx, EmptyState, ErrorState, Icon, Loading, Sheet, Skeleton, TestMemberBadge } from '@/components'
import { PeoplePicture, PersonPicture, type Person } from '@/features/connections/person'
import { capital } from '@/features/plans/when'
import { SafetySheet } from '@/features/safety'
import { api, call } from '@/lib/api/client'
import { isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { useRealtimeStatus } from '@/lib/realtime/provider'
import { AgentIdeas } from './agent-ideas'
import { ChatDetails, Introduction, list } from './chat-details'
import { ChatList, ChatListSkeleton } from './chat-list'
import { Composer } from './composer'
import { Thread } from './thread'
import { forgetConversation, useConversation, useConversations, useHistory, useOutbox, type Conversation as Chat } from './use-chat'
import { useFrame } from './use-frame'

export function ConversationScreen({ id }: { id: string }) {
  const frame = useRef<HTMLDivElement>(null)
  const { short } = useFrame(frame)
  const { data: me } = useMe()
  const chats = useConversations()
  return (
    <div ref={frame} className="flex h-dvh min-h-0">
      <aside aria-label="All chats" className="hidden w-84 shrink-0 flex-col border-r border-ink/10 bg-oat/45 lg:flex">
        <p className="display px-6 pt-7 pb-4 text-[1.75rem]"><Link href="/chats">Chats</Link></p>
        <div className="min-h-0 flex-1 overflow-y-auto px-3 pt-1 pb-6">
          {chats.data && me ? <ChatList chats={chats.data} me={me.id} current={id} compact /> : !chats.isError && <ChatListSkeleton rows={5} />}
        </div>
      </aside>
      {me && <Conversation key={id} id={id} me={me.id} short={short} />}
    </div>
  )
}

function Conversation({ id, me, short }: { id: string; me: string; short: boolean }) {
  const client = useQueryClient()
  const conversation = useConversation(id)
  const history = useHistory(id)
  const outbox = useOutbox(id)
  const agent = useQuery({ queryKey: [...keys.agent], queryFn: ({ signal }) => call(api.GET('/v1/agent', { signal })) })
  const [open, setOpen] = useState<'details' | 'ideas'>()
  const [report, setReport] = useState<Person>()

  const gone = [conversation.error, history.error].some((error) => isApiError(error) && error.status === 404)
  useEffect(() => {
    // On the way out, so that the page does not start loading it again.
    if (gone) return () => forgetConversation(client, id)
  }, [gone, client, id])

  const chat = conversation.data
  if (gone || !chat) {
    return (
      <div className="safe-top grid min-w-0 flex-1 content-center overflow-y-auto">
        {gone ? (
          <EmptyState spot="no-chats" title="This chat is not here" action={<ButtonLink href="/chats" variant="secondary">Go to your chats</ButtonLink>}>
            It was deleted, or you are no longer part of it.
          </EmptyState>
        ) : conversation.isError ? (
          <>
            <ErrorState error={conversation.error} onRetry={() => { void conversation.refetch(); void history.refetch() }} />
            <Link href="/chats" className="link mx-auto block w-fit py-3 font-bold">Go to your chats</Link>
          </>
        ) : <Loading label="Opening the chat" />}
      </div>
    )
  }

  const to = chat.kind === 'group' ? 'the group' : chat.title
  const details = <ChatDetails chat={chat} me={me} onReport={(person) => { setOpen(undefined); setReport(person) }} />

  return (
    <>
      <section aria-label={`Chat with ${chat.title}`} className="flex min-w-0 flex-1 flex-col">
        <Header chat={chat} onDetails={() => setOpen('details')} />
        <Reading chat={chat} me={me} onDetails={() => setOpen('details')} />
        <Reconnecting />
        {history.data ? (
          <Thread chat={chat} me={me} history={history.data} older={history.older} onOlder={() => void history.loadOlder()} outgoing={outbox.outgoing} onRetry={outbox.retry} onDiscard={outbox.discard} introduction={<Introduction chat={chat} />} />
        ) : (
          <div className="min-h-0 flex-1 overflow-y-auto">
            {history.isError ? <ErrorState title="The messages did not load" error={history.error} onRetry={() => void history.refetch()} /> : (
              <Loading label="Loading messages" className="mx-auto max-w-3xl space-y-3 px-5 pt-8"><Skeleton className="h-12 w-3/5" /><Skeleton className="ml-auto h-12 w-1/2" /><Skeleton className="h-20 w-2/3" /></Loading>
            )}
          </div>
        )}
        {chat.can_send ? (
          <Composer
            conversationId={id}
            to={to}
            onSend={outbox.send}
            tools={!short && (
              <button type="button" onClick={() => setOpen('ideas')} className="mb-2 flex min-h-11 items-center gap-2 rounded-full bg-paper px-3.5 text-[0.9375rem] font-bold ring-1 ring-ink/12 transition-colors hover:bg-white">
                <Avatar avatar={agent.data?.avatar_id} accent={agent.data?.accent} crop="portrait" size={26} />
                Private ideas
              </button>
            )}
          />
        ) : (
          <div role="status" className="safe-bottom border-t border-ink/10 bg-oat/60 px-5 pt-4 text-center leading-snug">
            <p className="font-bold">This chat is closed</p>
            <p className="mx-auto mt-0.5 max-w-md text-[0.9375rem] text-bark">{chat.closed_text || 'You can still read it, but nobody can write here any more.'}</p>
          </div>
        )}
      </section>
      <aside aria-label="About this chat" className="hidden w-88 shrink-0 overflow-y-auto border-l border-ink/10 bg-paper/60 px-6 py-8 xl:block">{details}</aside>

      <Sheet open={open === 'details'} onClose={() => setOpen(undefined)} title="About this chat">{details}</Sheet>
      <AgentIdeas open={open === 'ideas'} onClose={() => setOpen(undefined)} chat={chat} agent={agent.data} />
      {report && <SafetySheet
        name={report.first_name}
        subject={chat.group_id ? { kind: 'group', id: chat.group_id, profile_id: report.id } : { kind: 'conversation', id }}
        onClose={() => setReport(undefined)}
      />}
    </>
  )
}

function Header({ chat, onDetails }: { chat: Chat; onDetails: () => void }) {
  const person = chat.kind === 'direct' ? chat.members[0] : undefined
  return (
    <header className="safe-top flex flex-wrap items-center gap-2 border-b border-ink/10 bg-paper px-2.5 pb-2.5 sm:px-5">
      <Link href="/chats" className="grid size-12 shrink-0 place-items-center rounded-full hover:bg-ink/7 lg:hidden"><Icon name="back" /><span className="sr-only">Back to your chats</span></Link>
      {person ? <PersonPicture person={person} size={46} /> : <PeoplePicture people={chat.members} size={46} />}
      <div className="min-w-[6rem] flex-1 pl-1.5 leading-tight">
        <h1 className="flex flex-wrap items-center gap-x-2 text-[1.125rem] font-bold"><span className="max-w-full truncate">{chat.title}</span>{person?.test_member && <TestMemberBadge />}</h1>
        {!person && <p className="truncate text-[0.9375rem] text-bark">{chat.members.length ? `You, ${chat.members.map(({ first_name }) => first_name).join(', ')}` : 'Only you'}</p>}
      </div>
      <button type="button" onClick={onDetails} className="ml-auto min-h-11 shrink-0 rounded-full px-3.5 font-bold ring-1 ring-ink/15 hover:bg-white xl:hidden">About<span className="sr-only"> this chat</span></button>
    </header>
  )
}

/** Visible to everyone for as long as any agent may read along. */
function Reading({ chat, me, onDetails }: { chat: Chat; me: string; onDetails: () => void }) {
  const others = chat.members.filter(({ id }) => id !== me && chat.agents_reading.includes(id)).map(({ first_name }) => `${first_name}’s agent`)
  const readers = [...(chat.agent_access ? ['your agent'] : []), ...others]
  if (!readers.length || !chat.can_send) return null
  return (
    <p className="flex items-center gap-2 bg-sea-100 px-4 py-2 text-[0.9375rem] leading-snug text-sea-900 sm:px-6">
      <Icon name="eye" size={19} className="shrink-0" />
      <span className="min-w-0 flex-1">{capital(list(readers))} can read this chat.</span>
      {chat.agent_access && <button type="button" onClick={onDetails} className="link -my-2 min-h-11 shrink-0 font-bold xl:hidden">Change</button>}
    </p>
  )
}

function Reconnecting() {
  const status = useRealtimeStatus()
  return <p role="status" className={cx('text-center text-[0.875rem] text-bark', status === 'waiting' && 'px-4 pt-1.5')}>{status === 'waiting' && 'Reconnecting. Messages you missed will appear by themselves.'}</p>
}
