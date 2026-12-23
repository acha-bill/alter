'use client'

import Link from 'next/link'
import type { ReactNode } from 'react'
import { Avatar, cx, ErrorState, Icon, Loading, Scene, Skeleton, SpeechBubble } from '@/components'
import { useArt } from '@/lib/art'
import { isMissing, useCatalog, type MyAgent } from './api'

/** A page inside another one: a named way back, then the title. */
export function Subpage({ back, backLabel, title, wide, children }: { back: string; backLabel: string; title?: ReactNode; wide?: boolean; children: ReactNode }) {
  return (
    <div className={cx('mx-auto w-full px-5 pb-10 sm:px-8 lg:pt-8', wide ? 'max-w-6xl' : 'max-w-3xl')}>
      <Link href={back} className="-ml-2 inline-flex min-h-12 items-center gap-2 rounded-full px-2 font-bold text-bark hover:text-ink">
        <Icon name="back" size={20} />
        {backLabel}
      </Link>
      {title && <h1 className="display mt-2 mb-6 text-[2.125rem] sm:text-[2.75rem]">{title}</h1>}
      {children}
    </div>
  )
}

/** The member's own agent talking. `figure` stands it beside the words at full height. */
export function AgentSays({ agent, figure, live, children, className }: { agent: MyAgent; figure?: boolean; live?: boolean; children: ReactNode; className?: string }) {
  return (
    <div className={cx('flex items-end gap-4 sm:gap-5', className)}>
      {figure ? (
        <>
          <Avatar avatar={agent.avatar} accent={agent.accent} size={104} className="sm:hidden" />
          <Avatar avatar={agent.avatar} accent={agent.accent} size={150} className="max-sm:hidden" />
        </>
      ) : (
        <Avatar avatar={agent.avatar} accent={agent.accent} crop="portrait" size={52} />
      )}
      <div role={live ? 'status' : undefined} className="min-w-0 flex-1">
        <SpeechBubble speaker={agent.name} className={cx(figure && 'mb-6 sm:text-[1.1875rem]')}>{children}</SpeechBubble>
      </div>
    </div>
  )
}

/** A round look at the part of the island a category belongs to. */
export function PlaceWindow({ district, size = 56, className }: { district?: string; size?: number; className?: string }) {
  const { data: art } = useArt()
  const point = art?.world?.districts?.[district ?? 'plaza'] ?? { x: 0.47, y: 0.45 }
  return (
    <span aria-hidden="true" style={{ width: size, height: size }} className={cx('relative block shrink-0 overflow-hidden rounded-full shadow-clay ring-3 ring-paper', className)}>
      <Scene scene="world" focus={{ x: point.x, y: point.y - 0.02 }} zoom={5} sizes="480px" />
    </span>
  )
}

export function useCategory(id: string | undefined) {
  const { data } = useCatalog()
  return data?.categories.find((category) => category.id === id)
}

export function Section({ title, action, children, className }: { title: ReactNode; action?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={cx('mt-10', className)}>
      <div className="mb-4 flex flex-wrap items-baseline justify-between gap-x-5 gap-y-1">
        <h2 className="display text-[1.625rem]">{title}</h2>
        {action}
      </div>
      {children}
    </section>
  )
}

export function PageLoading({ label }: { label: string }) {
  return (
    <Loading label={label} className="space-y-5 pt-3">
      <Skeleton className="h-11 w-3/4" />
      <Skeleton className="h-36 rounded-xl" />
      <Skeleton className="h-5 w-full" />
      <Skeleton className="h-5 w-2/3" />
      <Skeleton className="h-14 w-56 rounded-full" />
    </Loading>
  )
}

/** Failed to load, or no longer there. Those are different things and are said differently. */
export function PageError({ error, onRetry, missing }: { error: unknown; onRetry: () => void; missing: { title: string; link: string; href: string } }) {
  if (!isMissing(error)) return <ErrorState error={error} onRetry={onRetry} />
  return (
    <div className="py-12 text-center">
      <h1 className="display text-[2rem]">{missing.title}</h1>
      <p className="mt-3 text-bark">It may have been removed, or the link is wrong.</p>
      <Link href={missing.href} className="link mt-5 inline-flex min-h-12 items-center font-bold">{missing.link}</Link>
    </div>
  )
}

export function Problem({ children }: { children: ReactNode }) {
  return children ? (
    <p role="alert" className="flex gap-2 rounded-md bg-clay-100 px-4 py-3 leading-snug font-bold text-clay-700">
      <Icon name="alert" size={20} className="mt-0.5 shrink-0" />
      <span>{children}</span>
    </p>
  ) : null
}
