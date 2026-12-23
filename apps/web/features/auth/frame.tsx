import type { ReactNode } from 'react'
import { at, Brand, Scene, SpeechBubble } from '@/components'

type Props = {
  title: ReactNode
  intro?: ReactNode
  /** What the agent at the door says. Useful, never only decoration. */
  says: ReactNode
  children: ReactNode
}

/** The doorstep: the cottage on the island, a few agents waiting outside, and one thing to do. */
export function AuthFrame({ title, intro, says, children }: Props) {
  return (
    <div className="flex min-h-dvh flex-col lg:grid lg:grid-cols-[1.05fr_1fr]">
      <header className="relative h-56 shrink-0 sm:h-80 lg:h-auto">
        <Scene scene="onboarding" focus={{ x: 0.5, y: 0.56 }} sizes="(min-width: 1024px) 52vw, 100vw" priority>
          <div style={at(0.4, 0.975)} className="w-[46%] -translate-y-full max-lg:hidden"><SpeechBubble tail="top" className="text-[1.1875rem]">{says}</SpeechBubble></div>
        </Scene>
        <Brand className="absolute top-3 left-3 bg-cream/90 px-4 text-ink sm:left-6 lg:top-8 lg:left-8" />
      </header>
      <main className="relative flex flex-1 justify-center rounded-t-xl bg-cream px-5 pb-12 max-lg:-mt-6 sm:px-8 lg:-ml-8 lg:items-center lg:rounded-l-xl lg:rounded-tr-none lg:px-14 lg:pt-8">
        <div className="w-full max-w-md animate-rise">
          <SpeechBubble tail="top" className="mx-auto mb-7 -translate-y-4 text-center text-[1rem] lg:hidden">{says}</SpeechBubble>
          <h1 className="display text-[2.375rem] sm:text-[3rem]">{title}</h1>
          {intro && <div className="mt-3 text-bark">{intro}</div>}
          <div className="mt-7">{children}</div>
        </div>
      </main>
    </div>
  )
}
