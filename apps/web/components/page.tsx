import type { ReactNode } from 'react'
import { cx } from './cx'

/** Standard page inside the shell. The World does not use it because it fills the screen. */
export function Page({ title, intro, action, wide, children }: {
  title: ReactNode
  /** One sentence: what this page is for. */
  intro?: ReactNode
  action?: ReactNode
  wide?: boolean
  children: ReactNode
}) {
  return (
    <div className={cx('mx-auto w-full px-5 pt-2 pb-10 sm:px-8 lg:pt-12', wide ? 'max-w-6xl' : 'max-w-3xl')}>
      <header className="mb-7 flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
        <div className="min-w-0">
          <h1 className="display text-[2.375rem] sm:text-[3rem]">{title}</h1>
          {intro && <p className="mt-2.5 max-w-xl text-bark">{intro}</p>}
        </div>
        {action}
      </header>
      {children}
    </div>
  )
}
