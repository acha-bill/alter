'use client'

import Link from 'next/link'
import type { ReactNode } from 'react'
import { ErrorState, Icon, Loading, Page, Skeleton } from '@/components'
import { SignOutButton } from '@/features/auth/sign-out'
import { Glyph } from '@/features/connections/glyph'
import { languageNames, zoneName } from '@/features/onboarding/places'
import { useMe, type Me } from '@/lib/me'
import { SectionIcon, sections, type Section } from './sections'
import { useBlocks, usePreferences, type Preferences } from './use-settings'

/** What is set now, so that nothing has to be opened just to check it. */
function current(slug: Section, me: Me, preferences?: Preferences, blocked?: number): string {
  switch (slug) {
    case 'profile': return `${me.first_name}. ${me.photo_url ? 'People you are connected to see your photo.' : 'No photo.'}`
    case 'area': return [me.area_label || 'No area', languageNames(me.languages).join(', ') || 'no languages', zoneName(me.timezone)].join('. ')
    case 'discoverability': return me.discoverable ? 'On. Other agents can find you.' : 'Off. Other agents cannot find you.'
    case 'dating': return me.dating_opt_in ? 'On' : 'Off'
    case 'notifications': return !preferences ? 'What you hear about, and when' : preferences.email_enabled ? `Emails on, ${preferences.email_mode === 'immediate' ? 'as things happen' : 'once a day'}` : 'Emails off. Everything is in your inbox here.'
    case 'blocked': return blocked === undefined ? 'See and unblock people' : blocked === 0 ? 'Nobody' : `${blocked} ${blocked === 1 ? 'person' : 'people'}`
    case 'data': return 'A file with everything we keep about you'
    case 'devices': return 'Change your password, or sign out everywhere'
    case 'delete': return 'Erases your agent, memories and chats for good'
  }
}

export function SettingsScreen() {
  const me = useMe()
  const preferences = usePreferences()
  const blocks = useBlocks()
  if (!me.data) {
    return (
      <Page title="Settings">
        {me.isError ? <ErrorState error={me.error} onRetry={() => void me.refetch()} /> : <Loading label="Loading your settings" className="space-y-3"><Skeleton className="h-20" /><Skeleton className="h-20" /><Skeleton className="h-20" /></Loading>}
      </Page>
    )
  }
  const { data } = me
  const rows = (slugs: Section[]) => slugs.map((slug) => (
    <Row key={slug} href={`/settings/${slug}`} title={sections.find((section) => section.slug === slug)!.title} icon={<SectionIcon slug={slug} />}>{current(slug, data, preferences.data, blocks.data?.length)}</Row>
  ))
  return (
    <Page title="Settings" intro={`Signed in as ${data.email}`}>
      <div className="space-y-9">
        <Group title="You">{rows(['profile', 'area'])}</Group>
        <Group title="Who can reach you">
          {rows(['discoverability', 'dating', 'blocked'])}
          <Row href="/agent?tab=memories" title="What your agent may share" icon={<Icon name="lock" />}>Review memories and choose who can hear each one</Row>
        </Group>
        <Group title="What you hear about">{rows(['notifications'])}</Group>
        <Group title="Your account">
          <Row href="/billing" title="Plan and billing" icon={<Glyph name="coin" size={24} />}>{data.plan === 'premium' ? 'You have Premium' : 'You are on the Free plan'}</Row>
          {rows(['data', 'devices', 'delete'])}
        </Group>
        {data.role === 'moderator' && <Group title="Moderator"><Row href="/moderation" title="Reports" icon={<Glyph name="flag" size={24} />}>Read what members reported and decide what to do</Row></Group>}
        <SignOutButton />
        <p className="flex flex-wrap gap-x-6 text-[0.9375rem]">
          {[['/privacy', 'Privacy'], ['/terms', 'Terms'], ['/terms#community-guidelines', 'Community guidelines']].map(([href, name]) => <Link key={href} href={href!} className="link inline-flex min-h-11 min-w-11 items-center">{name}</Link>)}
        </p>
      </div>
    </Page>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return <section><h2 className="display mb-3 text-[1.375rem]">{title}</h2><ul className="divide-y-2 divide-dashed divide-ink/10 rounded-lg bg-paper shadow-clay ring-1 ring-ink/10">{children}</ul></section>
}

function Row({ href, title, icon, children }: { href: string; title: string; icon: ReactNode; children: ReactNode }) {
  return (
    <li>
      <Link href={href} className="flex items-center gap-4 rounded-lg px-4.5 py-3.5 leading-snug transition-colors hover:bg-white">
        <span className="shrink-0 text-clay-600">{icon}</span>
        <span className="min-w-0 flex-1"><span className="block font-bold">{title}</span><span className="block text-[0.9375rem] text-bark [overflow-wrap:anywhere]">{children}</span></span>
        <Icon name="forward" size={19} className="shrink-0 text-bark" />
      </Link>
    </li>
  )
}
