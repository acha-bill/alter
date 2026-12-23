'use client'

import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react'
import { Brand, cx, Icon, Scene } from '@/components'
import { STEP_NAMES, stepNumber, type ScreenId } from './steps'

type Shell = { screen: ScreenId; back: (() => void) | null }
export const ShellContext = createContext<Shell | null>(null)

/** The last panel shown. Kept outside the panels because each screen mounts its own frame. */
let lastPanel: string | null = null

type Props = {
  title: ReactNode
  intro?: ReactNode
  /** The picture beside the panel. The cottage unless there is an agent to show. */
  stage?: ReactNode
  /** How much of a phone the picture takes. */
  stageHeight?: 'low' | 'middle' | 'high'
  /** Keeps the picture in view on a phone while the choices scroll. */
  pinned?: boolean
  /** Changes whenever the panel becomes a different screen, so it is announced and starts at the top. */
  part?: string | number
  /** Replaces the usual way back. */
  onBack?: () => void
  /** The main action. It stays in view on long screens. */
  footer?: ReactNode
  children?: ReactNode
}

/** A picture and one thing to do. Beside each other on a wide screen, above each other on a phone. */
export function Frame({ title, intro, stage, stageHeight = stage ? 'middle' : 'low', pinned, part, onBack, footer, children }: Props) {
  const { screen, back } = useContext(ShellContext)!
  const heading = useRef<HTMLHeadingElement>(null)
  const key = `${screen}/${part ?? ''}`

  useEffect(() => {
    // Not on arrival: the page itself has just been announced.
    if (lastPanel !== null && lastPanel !== key) {
      window.scrollTo({ top: 0 })
      heading.current?.focus({ preventScroll: true })
    }
    lastPanel = key
  }, [key])

  return (
    <div className="flex min-h-dvh flex-col lg:grid lg:grid-cols-[1fr_1.1fr]">
      <div
        className={cx(
          'relative shrink-0 overflow-hidden lg:sticky lg:top-0 lg:h-dvh',
          { low: 'h-[clamp(7rem,19dvh,11rem)]', middle: 'h-[clamp(9rem,24dvh,13rem)]', high: 'h-[max(13rem,37dvh)]' }[stageHeight],
          pinned && 'max-lg:sticky max-lg:top-0 max-lg:z-20',
        )}
      >
        {stage ?? <Scene scene="onboarding" focus={{ x: 0.5, y: 'var(--y)' }} sizes="(min-width: 1024px) 48vw, 100vw" priority className="[--y:0.58] lg:[--y:0.56]" />}
        <Brand className="absolute top-3 left-3 bg-cream/90 px-4 text-ink sm:left-6 lg:top-8 lg:left-8" />
      </div>
      <main className={cx('relative flex min-w-0 flex-1 flex-col bg-cream lg:-ml-8 lg:rounded-l-xl', !pinned && 'max-lg:-mt-6 max-lg:rounded-t-xl')}>
        <div className="mx-auto flex w-full max-w-xl flex-1 flex-col px-5 pt-4 sm:px-8 lg:pt-10">
          <Progress screen={screen} onBack={onBack ?? back} />
          <div key={key} className={cx('animate-rise pt-5', footer ? 'pb-9' : 'pb-14')}>
            <h1 ref={heading} tabIndex={-1} className="display text-[2.125rem] outline-none sm:text-[2.75rem]">{title}</h1>
            {intro && <div className="mt-3 text-bark">{intro}</div>}
            {children && <div className="mt-6">{children}</div>}
          </div>
        </div>
        {footer && (
          <div className="safe-bottom sticky bottom-0 z-10 border-t border-ink/10 bg-paper/95 pt-4 backdrop-blur-sm lg:rounded-bl-xl">
            <div className="mx-auto w-full max-w-xl px-5 sm:px-8 lg:pb-3">{footer}</div>
          </div>
        )}
      </main>
    </div>
  )
}

function Progress({ screen, onBack }: { screen: ScreenId; onBack: (() => void) | null }) {
  const number = stepNumber(screen)
  return (
    <div className="flex min-h-12 items-center gap-3">
      {onBack && (
        <button type="button" onClick={onBack} className="-ml-3 flex min-h-12 shrink-0 items-center gap-1.5 rounded-full px-3 font-bold hover:bg-ink/7">
          <Icon name="back" size={21} />
          Back
        </button>
      )}
      <div className="min-w-0 flex-1">
        <p className="text-right text-[0.9375rem] leading-tight text-bark">Step {number} of {STEP_NAMES.length}: {STEP_NAMES[number - 1]}</p>
        <div aria-hidden="true" className="mt-2 flex gap-1.5">
          {STEP_NAMES.map((name, index) => (
            <span key={name} className={cx('h-1.5 flex-1 rounded-full transition-colors duration-500', index < number ? 'bg-moss-600' : 'bg-sand/70')} />
          ))}
        </div>
      </div>
    </div>
  )
}
