'use client'

import { Avatar, cx, Scene } from '@/components'
import { useArt } from '@/lib/art'
import type { MyAgent } from '@/features/intentions/api'
import type { Discovery, Person } from './api'
import styles from './meeting.module.css'

const threads = { new: 'loose', seen: 'loose', saved: 'loose', investigating: 'loose', accepted: 'half', connected: 'together', passed: 'none', closed: 'none' } as const satisfies Record<Discovery['status'], string>

/** Where the two agents met, drawn on the part of the island this category belongs to. Decorative. */
export function Meeting({ agent, person, district, status, className }: { agent: MyAgent; person: Person; district?: string; status: Discovery['status']; className?: string }) {
  const { data: art } = useArt()
  const point = art?.world?.districts?.[district ?? 'plaza'] ?? { x: 0.47, y: 0.45 }
  const thread = threads[status]
  return (
    <div aria-hidden="true" className={cx('relative h-60 overflow-hidden rounded-xl shadow-lift sm:h-80', className)}>
      <Scene scene="world" priority focus={{ x: point.x, y: point.y - 0.03 }} zoom="var(--zoom)" sizes="2000px" className={cx('[--zoom:3.6] sm:[--zoom:2.6]', thread === 'none' && 'opacity-60 saturate-50')} />
      <div className="absolute inset-x-0 bottom-0 h-2/3 bg-linear-to-t from-moss-900/70 to-transparent" />
      <div className={cx('absolute inset-x-0 bottom-3 flex items-end justify-center sm:bottom-5', styles[thread])}>
        <Figure className={styles.mine} avatar={agent.avatar} accent={agent.accent} name={agent.name} />
        <div className="relative z-1 mb-16 w-[22%] max-w-40 sm:mb-24">
          {thread !== 'none' && (
            <svg viewBox="0 0 160 48" className="block w-full overflow-visible" fill="none" strokeWidth="5" strokeLinecap="round">
              {/* A cloth strap lies under the stitches, so they read on any painting. */}
              {thread !== 'loose' && <path d="M0 14C44 52 116 52 160 14" className="stroke-paper" strokeWidth="17" />}
              {thread === 'loose' && <path d="M0 14C44 52 116 52 160 14" className={cx('stroke-paper', styles.thread)} strokeWidth="7" />}
              {thread !== 'loose' && <g className={styles.sew}><path d="M0 14C44 52 116 52 160 14" className={cx('stroke-clay-500', styles.thread)} strokeWidth="5" /></g>}
              {thread === 'together' && (
                <g className={styles.knot}>
                  <circle cx="80" cy="42" r="21" className="fill-clay-500 stroke-paper" strokeWidth="4" />
                  {[[74, 36], [86, 36], [74, 48], [86, 48]].map(([x, y]) => <circle key={`${x}${y}`} cx={x} cy={y} r="3" className="fill-paper" />)}
                </g>
              )}
            </svg>
          )}
        </div>
        <Figure className={styles.theirs} avatar={person.agent.avatar_id} accent={person.agent.accent} name={person.agent.name} />
      </div>
    </div>
  )
}

function Figure({ avatar, accent, name, className }: { avatar?: string; accent?: string; name: string; className?: string }) {
  return (
    <div className={cx('flex w-[34%] max-w-52 flex-col items-center [container-type:inline-size]', className)}>
      <Avatar avatar={avatar} accent={accent} size={138} className="max-w-full sm:hidden [&_img]:max-h-[100cqw] [&_img]:max-w-full [&_img]:object-contain" />
      <Avatar avatar={avatar} accent={accent} size={200} className="max-w-full max-sm:hidden [&_img]:max-h-[100cqw] [&_img]:max-w-full [&_img]:object-contain" />
      <span className="-mt-1 max-w-full truncate rounded-full bg-paper px-3.5 py-0.5 text-[0.9375rem] font-bold shadow-clay">{name}</span>
    </div>
  )
}
