'use client'

import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react'
import { Brand, cx, Icon } from '@/components'
import { GuideStage } from './agent-stage'
import type { ScreenId } from './steps'

type Shell = { screen: ScreenId; back: (() => void) | null }
export const ShellContext = createContext<Shell | null>(null)

/** The last panel shown. Kept outside the panels because each screen mounts its own frame. */
let lastPanel: string | null = null

type Props = {
  title: ReactNode
  intro?: ReactNode
  /** Pip guides the member until they choose their own agent. */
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
    <div className="@container flex min-h-dvh flex-col lg:grid lg:grid-cols-[minmax(0,47fr)_minmax(0,53fr)]">
      <div
        className={cx(
          'relative shrink-0 lg:sticky lg:top-0 lg:min-h-dvh lg:self-start',
          { low: 'min-h-[clamp(150px,21svh,205px)]', middle: 'min-h-[clamp(170px,24svh,235px)]', high: 'min-h-[clamp(192px,29svh,288px)]' }[stageHeight],
          pinned && '@min-[18rem]:[@media(min-height:44rem)_and_(max-width:63.99rem)]:sticky max-lg:top-0 max-lg:z-20',
        )}
      >
        {stage ?? <GuideStage says={guideLine(screen, part)} />}
        <Brand className="absolute top-6 left-6 bg-cream/95 px-4 text-ink shadow-clay max-lg:hidden" />
      </div>
      <main className={cx('relative flex min-w-0 flex-1 flex-col bg-cream', !pinned && 'max-lg:-mt-3 max-lg:rounded-t-lg')}>
        <div className="mx-auto flex w-full max-w-xl flex-1 flex-col px-5 pt-2 sm:px-8 lg:pt-[clamp(1rem,5vh,4rem)]">
          <Progress screen={screen} onBack={onBack ?? back} />
          <div key={key} className={cx('animate-rise pt-3 [animation-duration:220ms] lg:pt-8', footer ? 'pb-6' : 'pb-12')}>
            <h1 ref={heading} tabIndex={-1} className="display text-[1.875rem] text-moss-900 outline-none sm:text-[2.5rem] lg:text-[2.75rem]">{title}</h1>
            {intro && <div className="mt-3 leading-snug text-bark">{intro}</div>}
            {children && <div className="mt-5">{children}</div>}
          </div>
        </div>
        {footer && (
          <div className="safe-bottom bottom-0 z-10 border-t border-ink/10 bg-cream/95 pt-3 backdrop-blur-sm @min-[18rem]:[@media(min-height:36rem)]:sticky">
            <div className="mx-auto w-full max-w-xl px-5 sm:px-8 lg:pb-3">{footer}</div>
          </div>
        )}
      </main>
    </div>
  )
}

function guideLine(screen: ScreenId, part?: string | number) {
  switch (screen) {
    case 'welcome': return 'Hi, I’m Pip. I’ll help you meet new people.'
    case 'you': return 'You can call me Pip.'
    case 'place': return 'Your city is as close as I’ll get.'
    case 'check': return part === 'done' ? 'Let’s see what stood out.' : 'I can adapt to how you like to meet people.'
    case 'result': return 'Does this sound like you?'
    default: return 'I’ll wait for your approval before I start.'
  }
}

// Extra questions and customisation stay in the same chapter.
const chapters = ['Your goal', 'About you', 'Your agent', 'Sharing', 'Your plan']
const chapter: Record<ScreenId, number> = {
  welcome: 0, you: 1, place: 1, check: 2, result: 2, personality: 2, look: 2, name: 2, about: 2, privacy: 3, intention: 4,
}

function Progress({ screen, onBack }: { screen: ScreenId; onBack: (() => void) | null }) {
  const index = chapter[screen]
  return (
    <div className="flex min-h-12 flex-wrap items-center justify-between gap-x-3 gap-y-1">
      {onBack ? (
        <button type="button" onClick={onBack} className="-ml-3 flex min-h-12 shrink-0 items-center gap-1.5 rounded-full px-3 font-bold hover:bg-ink/7">
          <Icon name="back" size={21} />
          Back
        </button>
      ) : <Brand className="lg:hidden" />}
      <div className="ml-auto flex min-w-0 flex-wrap items-center justify-end gap-x-3 gap-y-1">
        <p className="text-[0.9375rem] leading-tight font-bold text-bark">
          <span className="sr-only">Step {index + 1} of {chapters.length}. </span>{chapters[index]}
        </p>
        <div aria-hidden="true" className="flex gap-1">
          {chapters.map((name, i) => (
            <span key={name} className={cx('h-1.5 w-3 rounded-full transition-colors sm:w-5', i <= index ? 'bg-moss-600' : 'bg-sand/70')} />
          ))}
        </div>
      </div>
    </div>
  )
}
