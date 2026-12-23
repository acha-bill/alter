import { cx } from '@/components'
import { Face, type Person } from '@/features/connections/person'
import { joinedCount, TO_START, type Group } from './group'

/**
 * Places around a table, one for each person the group is meant for. Filled seats are
 * people who joined. Empty ones are only that: nobody's answer can be read from them.
 */
export function Seats({ group, me }: { group: Group; me: Person | null }) {
  const people = [...(me && group.my_state === 'joined' ? [me] : []), ...group.members]
  const total = Math.max(group.target_size, people.length)
  return (
    <div role="img" aria-label={`${joinedCount(group)} of ${group.target_size} places taken`} className="relative mx-auto aspect-square w-full max-w-72">
      <div className="absolute inset-[21%] grid place-content-center rounded-full bg-moss-100 text-center leading-none shadow-[inset_0_-10px_0_#d5dfca,var(--shadow-clay)]">
        <span className="display text-[2.75rem] text-moss-800">{joinedCount(group)}</span>
        <span className="mt-1 text-[0.9375rem] font-bold text-moss-800">of {group.target_size}</span>
      </div>
      {Array.from({ length: total }, (_, i) => {
        const angle = (i / total) * 2 * Math.PI - Math.PI / 2
        const person = people[i]
        const needed = !person && i < TO_START && group.state === 'forming'
        return (
          <span key={person?.id ?? i} className="absolute -translate-1/2" style={{ left: `${50 + 42 * Math.cos(angle)}%`, top: `${50 + 42 * Math.sin(angle)}%` }}>
            {person
              ? <span className="block animate-pop" style={{ animationDelay: `${i * 60}ms` }}><Face person={person} size={total > 8 ? 42 : 52} /></span>
              : <span className={cx('block rounded-full border-3 border-dashed', total > 8 ? 'size-10' : 'size-12', needed ? 'border-clay-500 bg-clay-100' : 'border-ink/25 bg-oat/60')} />}
          </span>
        )
      })}
    </div>
  )
}
