'use client'

import Link from 'next/link'
import { usePathname } from 'next/navigation'
import type { ReactNode } from 'react'
import { Brand, CountBadge, cx, Icon, Mark, OfflineBar, type IconName } from '@/components'
import { useMe, type Me } from '@/lib/me'

type Destination = { href: string; label: string; icon: IconName; also?: string[]; count?: (unread: Me['unread']) => number; unit?: string }

const destinations: Destination[] = [
  { href: '/world', label: 'World', icon: 'world' },
  { href: '/agent', label: 'Agent', icon: 'agent', count: (unread) => unread.approvals, unit: 'waiting for your answer' },
  { href: '/discoveries', label: 'Discoveries', icon: 'discoveries', count: (unread) => unread.discoveries, unit: 'new' },
  { href: '/chats', label: 'Chats', icon: 'chats', also: ['/groups'], count: (unread) => unread.chats, unit: 'unread' },
  { href: '/intentions', label: 'Goals', icon: 'intentions' },
]
const notifications: Destination = { href: '/notifications', label: 'Notifications', icon: 'bell', count: (unread) => unread.notifications, unit: 'unread' }
const settings: Destination = { href: '/settings', label: 'Settings', icon: 'settings', also: ['/billing', '/moderation'] }

const within = (path: string, base: string) => path === base || path.startsWith(`${base}/`)
const isActive = (path: string, { href, also = [] }: Destination) => [href, ...also].some((base) => within(path, base))

/**
 * Five destinations: a bar at the bottom of a phone, a rail on the left of a wide screen.
 * `--shell-top`, `--shell-bottom` and `--shell-left` tell full-screen pages such as the
 * World how much of each edge is covered.
 */
export function AppShell({ children }: { children: ReactNode }) {
  const path = usePathname()
  const { data: me } = useMe()
  // A conversation needs the whole phone screen; it has its own way back.
  const focused = /^\/(chats|groups)\/[^/]+/.test(path)
  const full = within(path, '/world')

  return (
    <div data-app-shell="" className="[--shell-bottom:0px] [--shell-left:0px] [--shell-top:0px] max-lg:[--shell-bottom:calc(5.75rem+env(safe-area-inset-bottom))] max-lg:[--shell-top:calc(4.25rem+env(safe-area-inset-top))] lg:[--shell-left:6.5rem]">
      <a href="#content" className="fixed top-3 left-3 z-50 -translate-y-20 rounded-full bg-ink px-5 py-3 font-bold text-paper focus:translate-y-0">Skip to content</a>
      <Rail path={path} me={me} />
      <div className="flex min-h-dvh flex-col lg:pl-[var(--shell-left)]">
        {/* The World explains being offline on the map itself. */}
        {!full && <OfflineBar />}
        {!focused && <PhoneHeader path={path} me={me} floating={full} />}
        <main id="content" tabIndex={-1} className={cx('flex min-w-0 flex-1 flex-col outline-none', !focused && !full && 'max-lg:pb-[var(--shell-bottom)]')}>{children}</main>
      </div>
      {!focused && <PhoneBar path={path} me={me} />}
    </div>
  )
}

function Count({ item, me, className }: { item: Destination; me?: Me; className?: string }) {
  return <CountBadge count={me && item.count ? item.count(me.unread) : 0} label={item.unit ?? ''} className={cx('absolute', className)} />
}

function PhoneHeader({ path, me, floating }: { path: string; me?: Me; floating: boolean }) {
  return (
    <header className={cx('safe-top z-20 flex items-center justify-between px-[min(1.25rem,5vw)] pb-2 lg:hidden', floating && 'pointer-events-none fixed inset-x-0 top-0')}>
      <Brand href="/world" className={cx('pointer-events-auto', floating && 'rounded-full bg-paper/92 px-4 shadow-clay')} />
      <nav aria-label="Account" className="pointer-events-auto flex gap-2">
        {[notifications, settings].map((item) => (
          <Link
            key={item.href}
            href={item.href}
            aria-current={isActive(path, item) ? 'page' : undefined}
            className={cx('relative grid size-[48px] place-items-center rounded-full shadow-clay ring-1 ring-ink/10', isActive(path, item) ? 'bg-moss-700 text-paper' : 'bg-paper')}
          >
            <Icon name={item.icon} />
            <span className="sr-only">{item.label}</span>
            <Count item={item} me={me} className="-top-1 -right-1" />
          </Link>
        ))}
      </nav>
    </header>
  )
}

function PhoneBar({ path, me }: { path: string; me?: Me }) {
  return (
    <nav aria-label="Main" className="pointer-events-none fixed inset-x-0 bottom-0 z-30 [body:has([data-typing])_&]:hidden px-2 pb-[max(0.5rem,env(safe-area-inset-bottom))] lg:hidden">
      <ul className="pointer-events-auto mx-auto flex max-w-lg rounded-[1.75rem] bg-paper p-1.5 shadow-lift ring-1 ring-ink/10">
        {destinations.map((item) => {
          const active = isActive(path, item)
          return (
            <li key={item.href} className="min-w-0 flex-1 max-[359px]:flex-auto">
              <Link
                href={item.href}
                aria-current={active ? 'page' : undefined}
                className={cx('relative flex min-h-15 flex-col items-center justify-center gap-0.5 text-center rounded-[1.375rem] text-[0.75rem] leading-tight font-bold transition-colors duration-200 max-[359px]:text-[0.6875rem]', active ? 'bg-moss-700 text-paper' : 'text-bark')}
              >
                <span>
                  <Icon name={item.icon} size={25} />
                </span>
                {item.label}
                <Count item={item} me={me} className="top-0 left-1/2 ml-2" />
              </Link>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}

function Rail({ path, me }: { path: string; me?: Me }) {
  const link = (item: Destination) => {
    const active = isActive(path, item)
    return (
      <li key={item.href}>
        <Link
          href={item.href}
          aria-current={active ? 'page' : undefined}
          className={cx('relative flex min-h-17 flex-col items-center justify-center gap-1 rounded-lg text-[0.875rem] leading-tight font-bold transition-colors duration-200', active ? 'bg-paper text-ink shadow-clay' : 'text-paper/85 hover:bg-white/10 hover:text-paper')}
        >
          <span>
            <Icon name={item.icon} size={27} />
          </span>
          {item.label}
          <Count item={item} me={me} className="top-0 left-1/2 ml-2" />
        </Link>
      </li>
    )
  }
  return (
    <div className="on-dark fixed inset-y-0 left-0 z-30 flex w-[6.5rem] flex-col overflow-y-auto bg-moss-800 px-1.5 py-5 max-lg:hidden">
      <Link href="/world" aria-label="Say Hi For Me, open your World" className="mx-auto mb-6 grid size-14 shrink-0 place-items-center rounded-full text-moss-200">
        <Mark className="size-10" />
      </Link>
      <nav aria-label="Main"><ul className="space-y-1.5">{destinations.map(link)}</ul></nav>
      <nav aria-label="Account" className="mt-auto pt-6"><ul className="space-y-1.5">{[notifications, settings].map(link)}</ul></nav>
    </div>
  )
}
