import type { ReactNode } from 'react'
import { cx } from './cx'
import { Icon } from './icons'

export type FitCheck = { key: string; label: string; state: 'met' | 'unmet' | 'unknown' }

export const checkLooks = {
  met: { icon: 'check', badge: 'bg-moss-600 text-paper', bar: 'bg-moss-600', words: 'Fits', text: 'text-moss-700' },
  unknown: { icon: 'info', badge: 'border-2 border-dashed border-ochre-700 text-ochre-700', bar: 'border border-dashed border-ochre-700 bg-ochre-100', words: 'Not known yet', text: 'text-ochre-700' },
  unmet: { icon: 'close', badge: 'bg-clay-600 text-paper', bar: 'bg-clay-500', words: 'Does not fit', text: 'text-clay-600' },
} as const

/** Counts of what was really checked. Never a percentage: that would claim more than anyone knows. */
export function fitWords(checks: readonly FitCheck[]): string {
  const of = (state: FitCheck['state']) => checks.filter((check) => check.state === state).length
  const met = of('met')
  const unknown = of('unknown')
  const unmet = of('unmet')
  if (!checks.length) return ''
  const all = `${met} of ${checks.length} ${checks.length === 1 ? 'check fits' : 'checks fit'}`
  return [met === checks.length ? (met === 1 ? 'The one check fits' : `All ${met} checks fit`) : all, unknown > 0 && `${unknown} not known yet`, unmet > 0 && `${unmet} ${unmet === 1 ? 'does' : 'do'} not fit`].filter(Boolean).join(' · ')
}

/** One segment for every check, so the length of the bar is itself honest. */
export function FitMeter({ checks, className }: { checks: readonly FitCheck[]; className?: string }) {
  if (!checks.length) return null
  const order = ['met', 'unknown', 'unmet'] as const
  return (
    <div className={className}>
      <p className="text-[0.9375rem] leading-snug font-bold text-moss-800">{fitWords(checks)}</p>
      <div aria-hidden="true" className="mt-1.5 flex max-w-xs gap-1">
        {order.flatMap((state) => checks.filter((check) => check.state === state).map(({ key, label }) => (
          <span key={`${key}${label}`} className={cx('h-2 flex-1 rounded-full', checkLooks[state].bar)} />
        )))}
      </div>
    </div>
  )
}

/** One established or open point. The mark and the words both carry the state. */
export function FitPoint({ state, note, children }: { state: FitCheck['state'] | 'guess'; note?: ReactNode; children: ReactNode }) {
  const look = checkLooks[state === 'guess' ? 'unknown' : state]
  return (
    <li className="flex items-start gap-2.5 leading-snug">
      <span aria-hidden="true" className={cx('grid size-5.5 shrink-0 place-items-center rounded-full', look.badge)}>
        <Icon name={state === 'guess' ? 'more' : look.icon} size={state === 'unknown' ? 12 : 13} strokeWidth={3} />
      </span>
      <span className="min-w-0">{note && <span className="font-bold">{note} </span>}{children}</span>
    </li>
  )
}

const tones = {
  live: 'bg-moss-100 text-moss-800 [--dot:var(--color-moss-500)]',
  found: 'bg-clay-100 text-clay-700 [--dot:var(--color-clay-500)]',
  waiting: 'bg-ochre-100 text-[#573a05] [--dot:var(--color-ochre-400)]',
  rest: 'bg-oat text-bark [--dot:var(--color-bark)]',
} as const

/** What something is doing now, in two or three words. `live` pulses because it is really running. */
export function StatusPill({ tone, children, className }: { tone: keyof typeof tones; children: ReactNode; className?: string }) {
  return (
    <span className={cx('inline-flex min-h-7 w-fit max-w-full items-center gap-2 rounded-full px-2.5 py-0.5 text-sm leading-tight font-bold', tones[tone], className)}>
      <span aria-hidden="true" className={cx('size-2 shrink-0 rounded-full bg-(--dot)', tone === 'live' && 'animate-shimmer')} />
      <span className="min-w-0">{children}</span>
    </span>
  )
}

/** A short run of real numbers. Zero is said plainly, never hidden or dressed up. */
export function Tally({ items, className }: { items: readonly { value: number; label: string }[]; className?: string }) {
  return (
    <dl className={cx('grid auto-cols-fr grid-flow-col divide-x divide-ink/10 rounded-lg bg-moss-50 py-2.5 text-center', className)}>
      {items.map(({ value, label }) => (
        <div key={label} className="flex min-w-0 flex-col-reverse justify-end px-1.5">
          <dt className="text-sm leading-tight text-bark">{label}</dt>
          <dd className="display text-[1.5rem] tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  )
}
