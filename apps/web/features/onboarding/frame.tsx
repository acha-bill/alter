'use client'

import { createContext, useContext, useEffect, useRef, type ReactNode } from 'react'
import { Brand, cx, Icon } from '@/components'
import { GuideStage } from './agent-stage'
import { phases, type ScreenId } from './steps'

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
  stageHeight?: 'compact' | 'low' | 'middle' | 'high'
  /** Keeps the picture in view on a phone while the choices scroll. */
  pinned?: boolean
  /** Changes whenever the panel becomes a different screen, so it is announced and starts at the top. */
  part?: string | number
  /** Replaces the usual way back. */
  onBack?: () => void
  /** Keep actions below the last choice on pages where a floating footer could cover it. */
  inlineFooter?: boolean
  /** The main action. It stays in view on long screens by default. */
  footer?: ReactNode
  children?: ReactNode
}

/** A picture and one thing to do. Beside each other on a wide screen, above each other on a phone. */
export function Frame({ title, intro, stage, stageHeight = stage ? 'middle' : 'low', pinned, part, onBack, inlineFooter, footer, children }: Props) {
  // Inside the member app the shell already provides a main landmark and navigation.
  const shell = useContext(ShellContext)
  const screen = shell?.screen ?? 'criteria'
  const Body = shell ? 'main' : 'div'
  const goBack = onBack ?? shell?.back
  const heading = useRef<HTMLHeadingElement>(null)
  const labels = ['About you', 'Your intent', 'Your agent', 'Review']
  const phase = phases[screen]
  const key = `${shell ? screen : 'new'}/${part ?? ''}`

  useEffect(() => {
    // Not on arrival: the page itself has just been announced.
    if (lastPanel !== null && lastPanel !== key) {
      window.scrollTo({ top: 0 })
      heading.current?.focus({ preventScroll: true })
    }
    lastPanel = key
  }, [key])

  return (
    <div className={cx('@container flex flex-col lg:grid lg:grid-cols-[minmax(0,47fr)_minmax(0,53fr)]', shell ? 'min-h-dvh' : 'flex-1')}>
      <div
        className={cx(
          'relative shrink-0 lg:sticky lg:top-0 lg:min-h-dvh lg:self-start',
          { compact: 'min-h-[clamp(200px,26svh,252px)]', low: 'min-h-[clamp(232px,36svh,368px)]', middle: 'min-h-[clamp(248px,38svh,384px)]', high: 'min-h-[clamp(264px,43svh,456px)]' }[stageHeight],
          pinned && screen !== 'name' && '@min-[22rem]:[@media(min-height:48rem)_and_(max-width:63.99rem)]:sticky max-lg:top-0 max-lg:z-20',
        )}
      >
        {stage ?? <GuideStage opening={screen === 'you'} says={guideLine(screen)} />}
        <div className="safe-top absolute top-0 left-3 lg:top-3 lg:left-6">
          {goBack ? (
            <button type="button" onClick={goBack} className="flex min-h-11 items-center gap-1.5 rounded-full bg-paper/95 pr-4 pl-3 font-bold shadow-clay hover:bg-paper">
              <Icon name="back" size={20} />
              Back
            </button>
          ) : <Brand className="bg-paper/95 px-3 shadow-clay" />}
        </div>
      </div>
      <Body className={cx('relative flex min-w-0 flex-1 flex-col bg-cream', !pinned && 'max-lg:-mt-5 max-lg:rounded-t-xl')}>
        <div className="mx-auto flex w-full max-w-xl flex-1 flex-col justify-center px-5 pt-5 sm:px-8 lg:pt-10">
          <div key={key} className={cx('animate-rise [animation-duration:240ms]', footer ? 'pb-4' : 'pb-8')}>
            {shell ? <div className="mb-5">
              <p className="mb-2 text-sm font-bold text-moss-800">{labels[phase - 1]} · Step {phase} of {labels.length}</p>
              <div className="flex gap-1.5" aria-hidden="true">{labels.map((label, index) =>
                <span key={label} className={cx('h-1 flex-1 rounded-full', index < phase ? 'bg-moss-600' : 'bg-ink/10')} />)}</div>
            </div> : <p className="mb-2 text-sm font-bold text-moss-800">New intent</p>}
            <h1 ref={heading} tabIndex={-1} className="display text-[clamp(1.625rem,7.5vw,2rem)] text-moss-900 outline-none sm:text-[2.5rem] lg:text-[2.75rem]">{title}</h1>
            {intro && <div className="mt-3 leading-snug text-bark">{intro}</div>}
            {children && <div className="mt-4">{children}</div>}
          </div>
        </div>
        {footer && (
          <div className={cx('safe-bottom bottom-0 z-10 bg-cream/95 pt-2 backdrop-blur-sm', !pinned && !inlineFooter && '@min-[18rem]:[@media(min-height:36rem)]:sticky')}>
            <div className="mx-auto w-full max-w-xl px-5 sm:px-8 lg:pb-3">{footer}</div>
          </div>
        )}
      </Body>
    </div>
  )
}

function guideLine(screen: ScreenId) {
  switch (screen) {
    case 'you': return 'Hi, I’m Pip. I’ll explore this map to find people you’d like to meet.'
    case 'place': return 'I can look for people near you, too.'
    default: return 'Let’s see where to start.'
  }
}
