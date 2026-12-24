'use client'

import Link from 'next/link'
import { Banner, Button, ButtonLink, cx, EmptyState, ErrorState, Icon, Loading, Page, Skeleton, type IconName } from '@/components'
import { Glyph, type GlyphName } from '@/features/connections/glyph'
import { useNow } from '@/features/plans/use-now'
import { dayLabel, isoDay, timeLabel } from '@/features/plans/when'
import type { Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { DeviceAlerts } from './device-alerts'
import { useMarkRead, useNotifications } from './use-notifications'

type Notification = Schemas['Notification']

const pictures: Record<Notification['kind'], { icon: IconName } | { glyph: GlyphName }> = {
  message: { icon: 'chats' }, discovery: { icon: 'discoveries' }, introduction: { glyph: 'people' }, investigation: { icon: 'eye' }, clarification: { icon: 'agent' }, group: { glyph: 'people' },
  activity: { glyph: 'calendar' }, follow_up: { glyph: 'heart' }, intention: { icon: 'intentions' }, summary: { icon: 'mail' }, billing: { glyph: 'coin' }, safety: { icon: 'alert' },
}

/** Only a path on this site, whatever the API sends. */
export const safeLink = (link: string) => (/^\/(?![/\\])/.test(link) ? link : undefined)

export function NotificationsScreen() {
  const list = useNotifications()
  const read = useMarkRead()
  const now = useNow()
  const items = list.data?.pages.flatMap((page) => page.items) ?? []
  const unread = list.data?.pages[0]?.unread ?? 0
  const days = new Map<string, Notification[]>()
  for (const item of items) {
    const day = isoDay(new Date(item.created_at))
    days.set(day, [...(days.get(day) ?? []), item])
  }

  return (
    <Page
      title="Notifications"
      intro={list.data ? (unread ? `${unread} you have not opened yet.` : 'Nothing new. You have seen everything.') : undefined}
      action={unread > 0 && <Button variant="secondary" icon="check" busy={read.isPending && read.variables.all} busyLabel="Marking" onClick={() => read.mutate({ all: true })}>Mark all as read</Button>}
    >
      <DeviceAlerts invitation />
      <ButtonLink href="/notifications/reminders" variant="secondary" className="mb-6">See your reminders</ButtonLink>
      {read.isError && <Banner tone="problem" className="mb-5">{errorMessage(read.error)}</Banner>}
      {!list.data ? (
        list.isError ? <ErrorState error={list.error} onRetry={() => void list.refetch()} /> : <Loading label="Loading your notifications" className="space-y-3"><Skeleton className="h-20" /><Skeleton className="h-20" /><Skeleton className="h-20" /></Loading>
      ) : items.length === 0 ? (
        <EmptyState title="Nothing here yet">When your agent finds someone, or somebody answers you, it is listed here.</EmptyState>
      ) : (
        <div className="space-y-7">
          {[...days].map(([day, group]) => (
            <section key={day}>
              <h2 className="mb-2.5 font-bold text-bark">{dayLabel(new Date(group[0]!.created_at), now)}</h2>
              <ul className="space-y-2.5">{group.map((item) => <Row key={item.id} item={item} onOpen={() => !item.read && read.mutate({ ids: [item.id] })} />)}</ul>
            </section>
          ))}
          {list.hasNextPage && <Button variant="secondary" busy={list.isFetchingNextPage} busyLabel="Loading" onClick={() => void list.fetchNextPage()}>Show older notifications</Button>}
        </div>
      )}
      <ButtonLink href="/settings/notifications" variant="quiet" icon="settings" className="mt-8">Choose what you hear about</ButtonLink>
    </Page>
  )
}

function Row({ item, onOpen }: { item: Notification; onOpen: () => void }) {
  const picture = pictures[item.kind] ?? { icon: 'bell' as const }
  const link = safeLink(item.link)
  const look = cx('flex w-full items-start gap-4 rounded-lg p-4 text-left leading-snug ring-1 transition-colors', item.read ? 'bg-paper/50 ring-ink/8 hover:bg-paper' : 'bg-paper shadow-clay ring-ink/10 hover:bg-white')
  const content = (
    <>
      <span className={cx('grid size-11 shrink-0 place-items-center rounded-full', item.kind === 'safety' ? 'bg-clay-100 text-clay-700' : item.read ? 'bg-oat text-bark' : 'bg-moss-100 text-moss-800')}>
        {'icon' in picture ? <Icon name={picture.icon} size={22} /> : <Glyph name={picture.glyph} size={22} />}
      </span>
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <span className={cx('block', item.read ? 'font-semibold' : 'font-bold')}>{!item.read && <span className="mr-2 inline-block size-2.5 rounded-full bg-clay-500 align-[1px]"><span className="sr-only">New: </span></span>}{item.title}</span>
        {item.body && <span className="mt-0.5 block text-[0.9375rem] whitespace-pre-line">{item.body}</span>}
        <time dateTime={item.created_at} className="mt-0.5 block text-[0.875rem] text-bark">{timeLabel(new Date(item.created_at))}</time>
      </span>
      {link && link !== '/notifications' && <Icon name="forward" size={19} className="mt-3 shrink-0 text-bark" />}
    </>
  )
  return (
    <li>
      {link && link !== '/notifications' ? <Link href={link} onClick={onOpen} className={look}>{content}</Link>
        : item.read ? <div className={look}>{content}</div>
          : <button type="button" onClick={onOpen} className={look}>{content}<span className="sr-only">Mark as read</span></button>}
    </li>
  )
}
