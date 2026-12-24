'use client'

import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import type { ReactNode } from 'react'
import { Banner } from '@/components'
import { EndContact } from '@/features/connections/end-contact'
import { PeoplePicture, personFacts, PersonName, PersonPicture, type Person } from '@/features/connections/person'
import { useCategories } from '@/features/connections/use-connections'
import { useNow } from '@/features/plans/use-now'
import { longDay } from '@/features/plans/when'
import { Switch } from '@/features/settings/switch'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useUpdateConversation, type Conversation } from './use-chat'

type Props = {
  chat: Conversation
  me: string
  onReport: (person: Person) => void
}

/** Everything about a chat that is not a message. A sheet on small screens, a column on wide ones. */
export function ChatDetails({ chat, me, onReport }: Props) {
  const group = chat.kind === 'group'
  const person = group ? undefined : chat.members[0]
  return (
    <div className="space-y-8 leading-snug">
      {person ? (
        <div className="flex flex-col items-center text-center">
          <PersonPicture person={person} size={104} />
          <p className="mt-3 text-[1.25rem]"><PersonName person={person} className="justify-center" /></p>
          {person.headline && <p className="mt-1">{person.headline}</p>}
          <p className="mt-1 text-[0.9375rem] text-bark">{[...personFacts(person), person.verified && 'Confirmed email address'].filter(Boolean).join(' · ')}</p>
        </div>
      ) : (
        <div className="flex flex-col items-center text-center">
          <PeoplePicture people={chat.members} size={96} />
          <p className="mt-3 text-[1.25rem] font-bold">{chat.title}</p>
          {chat.group_id && <Link href={`/groups/${chat.group_id}`} className="link mt-1 inline-flex min-h-11 items-center font-bold">Open the group page</Link>}
        </div>
      )}

      <Introduction chat={chat} plain />

      {chat.can_send && <Part title="Your agent"><AgentAccess chat={chat} me={me} /></Part>}

      {person && (
        <Part title={`You and ${person.first_name}`}>
          <div className="flex flex-col items-start">
            {chat.can_send && chat.connection_id && <EndContact connectionId={chat.connection_id} name={person.first_name} trigger={(open) => <TextButton onClick={open}>End contact</TextButton>} />}
            <TextButton onClick={() => onReport(person)}>Report {person.first_name}</TextButton>
          </div>
          <p className="mt-1 text-[0.9375rem] text-bark">You’ll see what happens before you confirm.</p>
        </Part>
      )}
      {group && (
        <Part title="In this chat">
          <ul className="space-y-3">
            {chat.members.map((member) => (
              <li key={member.id} className="flex items-center gap-3">
                <PersonPicture person={member} size={44} />
                <PersonName person={member} className="flex-1" />
                <button type="button" onClick={() => onReport(member)} className="link min-h-11 text-[0.9375rem]">Report<span className="sr-only"> {member.first_name}</span></button>
              </li>
            ))}
          </ul>
          <p className="mt-3 text-[0.9375rem] text-bark">And you. New members see only what is written after they join.</p>
        </Part>
      )}
    </div>
  )
}

function Part({ title, children }: { title: string; children: ReactNode }) {
  return <section className="border-t-2 border-dashed border-ink/12 pt-5"><h2 className="display mb-3 text-[1.375rem]">{title}</h2>{children}</section>
}

function TextButton({ onClick, children }: { onClick: () => void; children: ReactNode }) {
  return <button type="button" onClick={onClick} className="link min-h-11 font-bold">{children}</button>
}

/** Off by default. States exactly what is read, when, and who can tell. */
function AgentAccess({ chat, me }: { chat: Conversation; me: string }) {
  const update = useUpdateConversation(chat.id)
  const on = (update.isPending ? update.variables.agent_access : undefined) ?? chat.agent_access
  const others = chat.members.filter(({ id }) => chat.agents_reading.includes(id) && id !== me).map(({ first_name }) => first_name)
  const everyone = chat.kind === 'group' ? 'Everyone in this chat' : chat.title
  return (
    <>
      <Switch
        label="My agent may read this chat"
        checked={on}
        busy={update.isPending}
        onChange={(agent_access) => update.mutate({ agent_access })}
        description={on
          ? `When you ask for ideas, your agent reads the last 30 messages, including what others wrote. It does not save them and never writes here. ${everyone} can see that this is on.`
          : `Your agent cannot read any message here. If you turn this on, it reads the last 30 messages, including what others wrote, each time you ask for ideas. ${everyone} will see that it is on.`}
      />
      <p role="status" className="mt-2 text-[0.9375rem] font-bold text-moss-700">{update.isSuccess && `Saved. Your agent ${chat.agent_access ? 'may read' : 'cannot read'} this chat.`}</p>
      {update.isError && <Banner tone="problem" className="mt-3">{errorMessage(update.error)}</Banner>}
      {others.length > 0 && <p className="mt-3 text-[0.9375rem] text-bark">{list(others)} also {others.length === 1 ? 'lets their agent' : 'let their agents'} read this chat.</p>}
    </>
  )
}

export const list = (names: readonly string[]) => new Intl.ListFormat('en-GB').format(names)

/** Why these people are talking: the reason both of them were given. */
export function Introduction({ chat, plain }: { chat: Conversation; plain?: boolean }) {
  const now = useNow()
  const { label } = useCategories()
  const connection = useQuery({
    queryKey: [...keys.connections, chat.connection_id],
    enabled: Boolean(chat.connection_id) && chat.can_send,
    queryFn: ({ signal }) => call(api.GET('/v1/connections/{id}', { params: { path: { id: chat.connection_id! } }, signal })),
  })
  const person = chat.members[0]
  const title = chat.kind === 'group' ? 'What this group is for' : `Why you and ${chat.title} were introduced`
  const facts = connection.data && `${label(connection.data.category)}. You both said yes, and met here on ${longDay(new Date(connection.data.connected_at), now)}.`
  if (plain) return <Part title={title}><p className="whitespace-pre-line">{chat.context}</p>{facts && <p className="mt-2 text-[0.9375rem] text-bark">{facts}</p>}</Part>
  return (
    <div className="mx-auto mb-2 flex max-w-md flex-col items-center px-3 pt-2 text-center leading-snug">
      {chat.kind === 'direct' && person ? <PersonPicture person={person} size={84} /> : <PeoplePicture people={chat.members} size={84} />}
      <h2 className="display mt-3 text-[1.375rem]">{title}</h2>
      <p className="mt-1.5 whitespace-pre-line">{chat.context}</p>
      {facts && <p className="mt-1.5 text-[0.9375rem] text-bark">{facts}</p>}
    </div>
  )
}
