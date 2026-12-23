import { cx } from '@/components'
import type { levelOf } from './copy'

/** The same question under each privacy level: exactly what would be said back. */
export function HeardExample({ asks, fact, level, you, className }: { asks: string; fact: string; level: ReturnType<typeof levelOf>; you: string; className?: string }) {
  return (
    <div aria-live="polite" className={cx('rounded-lg bg-oat/70 px-4 py-4', className)}>
      <p className="text-[0.9375rem] font-bold text-bark">For example</p>
      <div className="mt-2.5 space-y-2.5 leading-snug">
        <p className="w-fit max-w-[88%] rounded-md rounded-bl-[4px] bg-paper px-3.5 py-2.5"><span className="block text-[0.875rem] font-bold text-clay-600">Another agent</span>{asks}</p>
        <p key={level.value} className="ml-auto w-fit max-w-[88%] animate-pop rounded-md rounded-br-[4px] bg-moss-700 px-3.5 py-2.5 text-paper"><span className="block text-[0.875rem] font-bold text-moss-200">Your agent</span>{level.heard(fact, you)}</p>
      </div>
      <p className="mt-3 text-[0.9375rem] leading-snug text-bark">{level.effect}</p>
    </div>
  )
}
