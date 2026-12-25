'use client'

import Link from 'next/link'
import { Avatar, cx, FitMeter, FitPoint, Icon, Scene, TestMemberBadge } from '@/components'
import { useArt } from '@/lib/art'
import { useCategory } from '@/features/intentions/parts'
import type { Summary } from './api'
import { evidence, facts, standing } from './words'

export function DiscoveryList({ items, heading }: { items: readonly Summary[]; heading: 'h2' | 'h3' }) {
  return <ul className="space-y-4">{items.map((item) => <DiscoveryCard key={item.id} item={item} heading={heading} />)}</ul>
}

/** One person, with the evidence for them. A photo appears only after both have said yes. */
function DiscoveryCard({ item, heading: Heading }: { item: Summary; heading: 'h2' | 'h3' }) {
  const { data: art } = useArt()
  const category = useCategory(item.category)
  const point = art?.world?.districts?.[category?.district ?? 'plaza'] ?? { x: 0.47, y: 0.45 }
  const { person, status } = item
  const over = status === 'passed' || status === 'closed'
  const fresh = status === 'new'
  const { fits, unknown } = evidence(item)
  const open = !over && status !== 'connected'
  return (
    <li className={cx('group relative overflow-hidden rounded-xl ring-1 ring-ink/8 transition-transform duration-300 ease-settle hover:-translate-y-0.5', over ? 'bg-paper/65 shadow-clay' : 'bg-paper shadow-lift')}>
      <div className="flex min-h-40">
        <div aria-hidden="true" className="relative w-[29%] max-w-48 shrink-0 overflow-hidden">
          <Scene scene="world" focus={{ x: point.x, y: point.y - 0.02 }} zoom={5} sizes="1000px" className={cx(over && 'opacity-60 saturate-50')} />
          <div className="absolute inset-x-0 bottom-0 h-1/2 bg-linear-to-t from-moss-900/60 to-transparent" />
          <Avatar avatar={person.agent.avatar_id} accent={person.agent.accent} size={108} className={cx('absolute bottom-3 left-1/2 -translate-x-1/2 sm:hidden', over && 'opacity-80')} />
          <Avatar avatar={person.agent.avatar_id} accent={person.agent.accent} size={140} className={cx('absolute bottom-3 left-1/2 -translate-x-1/2 max-sm:hidden', over && 'opacity-80')} />
        </div>
        <div className="min-w-0 flex-1 p-4 sm:p-6">
          <p className={cx('flex items-start gap-2 text-[0.9375rem] leading-snug', fresh ? 'font-bold text-clay-700' : 'text-bark')}>
            {fresh && <span aria-hidden="true" className="mt-1.5 size-2.5 shrink-0 rounded-full bg-clay-500" />}
            <span>{standing(item)}{item.via_link && !fresh && '. Came through your link'}</span>
          </p>
          <Heading className="display mt-2 text-[1.1875rem] hyphens-auto min-[22.5rem]:text-[1.375rem] sm:text-[1.75rem]">{item.headline}</Heading>
          <p className="mt-2 flex flex-wrap items-center gap-x-2 gap-y-1.5 leading-snug">
            <strong>{person.first_name}</strong>
            {person.test_member && <TestMemberBadge />}
            {facts(person) && <span className="basis-full text-[0.9375rem] text-bark">{facts(person)}</span>}
          </p>
        </div>
      </div>
      <div className={cx('px-4 pt-3.5 pb-1.5 sm:px-6', open && 'bg-moss-50')}>
        {open && <>
          <FitMeter checks={item.checks} />
          {(fits.length > 0 || unknown.length > 0) && <ul className="mt-2.5 space-y-1.5 text-[0.9375rem] sm:text-base">
            {fits.slice(0, 2).map((label) => <FitPoint key={label} state="met">{label}</FitPoint>)}
            {unknown.slice(0, 1).map((label) => <FitPoint key={label} state="unknown" note="Still to find out:">{label}</FitPoint>)}
          </ul>}
        </>}
        <Link href={`/discoveries/${item.id}`} className="inline-flex min-h-12 items-center gap-2 font-bold after:absolute after:inset-0 after:rounded-xl group-hover:underline focus-visible:outline-none focus-visible:after:outline-3 focus-visible:after:-outline-offset-3 focus-visible:after:outline-sea-700">
          {over || status === 'connected' ? 'See how it went' : status === 'accepted' ? 'See where it stands' : 'Read why and decide'}
          <span className="sr-only"> about {person.first_name}</span>
          <Icon name="forward" size={19} className="shrink-0" />
        </Link>
      </div>
    </li>
  )
}
