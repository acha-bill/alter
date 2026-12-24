'use client'

import Link from 'next/link'
import { Button, ButtonLink, EmptyState, ErrorState, Loading, Page, Skeleton } from '@/components'
import { Glyph } from '@/features/connections/glyph'
import { PersonName, PersonPicture } from '@/features/connections/person'
import { useConnections } from '@/features/connections/use-connections'
import { useNow } from '@/features/plans/use-now'
import { capital, whenLabel } from '@/features/plans/when'
import { useNotificationOptions, usePreferences } from '@/features/settings/use-settings'
import { CancelReminder } from './cancel-reminder'
import { arrival } from './reminder'
import { useReminders } from './use-reminders'

/** Everything the member's agent will remind them of, however it was set. */
export function RemindersScreen() {
  const reminders = useReminders()
  const connections = useConnections()
  const preferences = usePreferences()
  const { email } = useNotificationOptions()
  const now = useNow()
  return (
    <Page title="Reminders" intro="What your agent will remind you about, soonest first. Only you can see these.">
      <Link href="/notifications" className="link -mt-3 mb-5 inline-flex min-h-11 items-center font-bold">Back to notifications</Link>
      {!reminders.data ? (
        reminders.isError ? <ErrorState error={reminders.error} onRetry={() => void reminders.refetch()} /> : <Loading label="Loading your reminders" className="space-y-3"><Skeleton className="h-32" /><Skeleton className="h-32" /></Loading>
      ) : reminders.data.length === 0 ? (
        <EmptyState title="No reminders waiting" action={<ButtonLink href="/agent" variant="secondary">Talk to your agent</ButtonLink>}>
          Ask your agent to remind you about something, like booking a court tomorrow.
        </EmptyState>
      ) : (
        <ul className="space-y-3">
          {reminders.data.map((item) => {
            const due = new Date(item.due_at)
            const connection = connections.data?.items.find(({ id }) => id === item.connection_id)
            return (
              <li key={item.id} className="rounded-lg bg-paper p-4 leading-snug shadow-clay ring-1 ring-ink/10">
                <h2 className="text-[1.125rem] font-bold [overflow-wrap:anywhere]">{item.body}</h2>
                <p className="mt-1.5 flex items-center gap-2"><Glyph name="calendar" size={20} className="text-bark" /><time dateTime={item.due_at}>{due <= now ? 'Arriving now' : capital(whenLabel(due, now))}</time></p>
                {connection && (
                  <div className="mt-2 flex items-center gap-2.5">
                    <PersonPicture person={connection.person} size={36} />
                    <span>About <PersonName person={connection.person} className="inline-flex" /></span>
                  </div>
                )}
                <div className="mt-2 flex flex-wrap items-center gap-x-5 gap-y-1">
                  {connection && <Link href={`/chats/${connection.conversation_id}`} className="link inline-flex min-h-11 items-center font-bold">Open your chat with {connection.person.first_name}</Link>}
                  <CancelReminder reminder={item} trigger={(open) => <Button variant="secondary" onClick={open}>Cancel reminder<span className="sr-only">: {item.body}</span></Button>} />
                </div>
              </li>
            )
          })}
        </ul>
      )}
      <section className="mt-8 leading-snug">
        <h2 className="font-bold">How reminders arrive</h2>
        <p className="mt-1 text-bark">{arrival(email ? preferences.data : undefined)}</p>
        <Link href="/settings/notifications" className="link inline-flex min-h-11 items-center font-bold">Notification settings</Link>
      </section>
    </Page>
  )
}
