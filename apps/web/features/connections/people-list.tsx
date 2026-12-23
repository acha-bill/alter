'use client'

import Link from 'next/link'
import { useState, type ReactNode } from 'react'
import { ButtonLink, EmptyState, ErrorState, IconButton, Loading, Sheet, Skeleton } from '@/components'
import { useNow } from '@/features/plans/use-now'
import { longDay } from '@/features/plans/when'
import { SafetySheet, type SafetyStep } from '@/features/safety'
import { EndContact } from './end-contact'
import { personFacts, PersonName, PersonPicture } from './person'
import { useCategories, useConnections, type Connection } from './use-connections'

/** Everyone the member is connected to. Dialogs live here because ending contact removes the row. */
export function PeopleList() {
  const connections = useConnections()
  const { label } = useCategories()
  const now = useNow()
  const [chosen, setChosen] = useState<Connection>()
  const [menu, setMenu] = useState(false)
  const [safety, setSafety] = useState<SafetyStep>()

  if (!connections.data) {
    return connections.isError
      ? <ErrorState error={connections.error} onRetry={() => void connections.refetch()} />
      : <Loading label="Loading your people" className="space-y-3"><Skeleton className="h-28" /><Skeleton className="h-28" /></Loading>
  }
  const people = connections.data.items
  const gone = chosen && !people.some(({ id }) => id === chosen.id)
  return (
    <>
      {people.length ? (
        <>
          <p className="mb-4 text-bark">People you are connected to. They can write to you, and you can invite them to groups.</p>
          <ul className="space-y-3">
            {people.map((connection) => (
              <li key={connection.id} className="rounded-lg bg-paper p-4 shadow-clay ring-1 ring-ink/10">
                <div className="flex items-start gap-4">
                  <PersonPicture person={connection.person} size={64} />
                  <div className="min-w-0 flex-1 leading-snug">
                    <h2 className="text-[1.125rem]"><PersonName person={connection.person} /></h2>
                    {connection.person.headline && <p>{connection.person.headline}</p>}
                    <p className="mt-0.5 text-[0.9375rem] text-bark">{personFacts(connection.person).join(' · ')}</p>
                  </div>
                  <IconButton icon="more" label={`End contact, block or report ${connection.person.first_name}`} onClick={() => { setChosen(connection); setMenu(true) }} />
                </div>
                <p className="mt-3 text-[0.9375rem] leading-snug text-bark">{label(connection.category)}. You met on {longDay(new Date(connection.connected_at), now)}.</p>
                <Link href={`/chats/${connection.conversation_id}`} className="link mt-1 inline-flex min-h-11 items-center font-bold">Open your chat with {connection.person.first_name}</Link>
              </li>
            ))}
          </ul>
        </>
      ) : (
        <EmptyState title="Nobody yet" action={<ButtonLink href="/discoveries" variant="secondary">See who your agent has found</ButtonLink>}>
          People appear here once you and they have both said yes to an introduction.
        </EmptyState>
      )}
      {chosen && (
        <>
          <Sheet open={menu && !gone} onClose={() => setMenu(false)} title={`You and ${chosen.person.first_name}`}>
            <p>{chosen.summary}</p>
            <ul className="mt-5 divide-y-2 divide-dashed divide-ink/10 border-t-2 border-dashed border-ink/10">
              <li><EndContact connectionId={chosen.id} name={chosen.person.first_name} trigger={(open) => <Choice title="End contact" onClick={open}>The chat closes for both of you. {chosen.person.first_name} is not told why.</Choice>} /></li>
              <li><Choice title={`Block or report ${chosen.person.first_name}`} onClick={() => { setMenu(false); setSafety('menu') }}>The next screen explains what each one does.</Choice></li>
            </ul>
          </Sheet>
          <SafetySheet step={safety} onClose={() => setSafety(undefined)} name={chosen.person.first_name} subject={{ kind: 'conversation', id: chosen.conversation_id }} />
        </>
      )}
    </>
  )
}

function Choice({ title, onClick, children }: { title: string; onClick: () => void; children: ReactNode }) {
  return (
    <button type="button" onClick={onClick} className="block w-full rounded-sm py-3.5 text-left leading-snug">
      <span className="link block font-bold">{title}</span>
      <span className="mt-0.5 block text-[0.9375rem] text-bark">{children}</span>
    </button>
  )
}
