'use client'

import Link from 'next/link'
import type { ReactNode } from 'react'
import { cx, Icon, type IconName } from '@/components'
import { Glyph, type GlyphName } from '@/features/connections/glyph'
import { useBlocks } from './use-settings'

/** Everything under /settings, in the order it is listed. */
export const sections = [
  { slug: 'profile', title: 'Name and photo', icon: 'agent' },
  { slug: 'area', title: 'My location', glyph: 'place' },
  { slug: 'sharing', title: 'What I share', icon: 'lock' },
  { slug: 'social', title: 'Social behaviour', icon: 'chats' },
  { slug: 'discoverability', title: 'Being found', icon: 'eye' },
  { slug: 'notifications', title: 'Notifications and emails', icon: 'bell' },
  { slug: 'blocked', title: 'Blocked people', glyph: 'block' },
  { slug: 'data', title: 'Download my data', glyph: 'down' },
  { slug: 'devices', title: 'Password and devices', glyph: 'device' },
  { slug: 'delete', title: 'Delete my account', glyph: 'bin' },
] as const satisfies readonly { slug: string; title: string; icon?: IconName; glyph?: GlyphName }[]

export type Section = (typeof sections)[number]['slug']

export function SectionIcon({ slug, size = 24 }: { slug: Section; size?: number }) {
  const section = sections.find((item) => item.slug === slug)!
  return 'icon' in section ? <Icon name={section.icon} size={size} /> : <Glyph name={section.glyph} size={size} />
}

export function SettingsLayout({ current, title, intro, children }: { current: Section; title: string; intro?: ReactNode; children: ReactNode }) {
  const blocks = useBlocks()
  return (
    <div className="mx-auto grid w-full max-w-5xl gap-x-14 px-5 pt-2 pb-14 sm:px-8 lg:grid-cols-[17rem_1fr] lg:pt-12">
      <nav aria-label="Settings" className="hidden lg:block">
        <Link href="/settings" className="display text-[1.75rem]">Settings</Link>
        <ul className="mt-5 space-y-1">
          {sections.filter(({ slug }) => slug !== 'blocked' || blocks.data?.length).map(({ slug, title: name }) => (
            <li key={slug}>
              <Link href={`/settings/${slug}`} aria-current={slug === current ? 'page' : undefined} className={cx('flex min-h-11 items-center gap-3 rounded-md px-3 py-2 leading-snug transition-colors', slug === current ? 'bg-paper font-bold shadow-clay' : 'hover:bg-oat')}>
                <span className={slug === current ? 'text-clay-600' : 'text-bark'}><SectionIcon slug={slug} size={21} /></span>{name}
              </Link>
            </li>
          ))}
        </ul>
      </nav>
      <div className="min-w-0 max-w-2xl">
        <Link href="/settings" className="-ml-1 inline-flex min-h-11 items-center gap-1.5 font-bold lg:hidden"><Icon name="back" size={20} />All settings</Link>
        <h1 className="display text-[2.125rem] sm:text-[2.625rem]">{title}</h1>
        {intro && <p className="mt-2.5 text-bark">{intro}</p>}
        <div className="mt-7 space-y-8">{children}</div>
      </div>
    </div>
  )
}

export function Part({ title, children }: { title?: string; children: ReactNode }) {
  return <section className="space-y-3">{title && <h2 className="display text-[1.375rem]">{title}</h2>}{children}</section>
}
