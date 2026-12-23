import type { ReactNode } from 'react'
import { cx } from './cx'

const tails = {
  left: 'bottom-5 -left-2 rounded-bl-[4px]',
  right: '-right-2 bottom-5 rounded-tr-[4px]',
  bottom: '-bottom-2 left-10 rounded-br-[4px]',
  'bottom-right': 'right-8 -bottom-2 rounded-br-[4px]',
  top: '-top-2 left-10 rounded-tl-[4px]',
}

/** Words said by an agent. `speaker` names who is talking when that is not obvious. */
export function SpeechBubble({ speaker, tail = 'left', tone = 'paper', children, className }: {
  speaker?: ReactNode
  /** The side the speaker stands on. */
  tail?: keyof typeof tails | 'none'
  tone?: 'paper' | 'moss'
  children: ReactNode
  className?: string
}) {
  const look = tone === 'moss' ? 'bg-moss-700 text-paper' : 'bg-paper text-ink'
  return (
    <div className={cx('relative rounded-lg px-5 py-4 leading-snug shadow-lift', look, className)}>
      {tail !== 'none' && <span aria-hidden="true" className={cx('absolute size-5 rotate-45', tails[tail], look)} />}
      <div className="relative">
        {speaker && <p className={cx('mb-1 text-[0.9375rem] font-bold', tone === 'moss' ? 'text-moss-200' : 'text-clay-600')}>{speaker}</p>}
        {children}
      </div>
    </div>
  )
}
