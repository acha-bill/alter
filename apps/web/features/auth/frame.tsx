import type { ReactNode } from 'react'
import { Avatar, Brand, Scene, SpeechBubble } from '@/components'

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
      <header className="relative flex items-center justify-center px-5 pt-3 lg:p-6">
        <div className="relative aspect-4/5 w-full max-w-[80svh] overflow-hidden rounded-xl max-lg:hidden">
          <Scene scene="onboarding" sizes="50vw" priority />
        </div>
        <div className="w-full max-w-md lg:absolute lg:top-10 lg:left-10 lg:w-auto">
          <Brand className="bg-cream/90 text-ink lg:px-4" />
        </div>
      </header>
      <main className="flex flex-1 justify-center px-5 pt-5 pb-12 sm:px-8 lg:items-center lg:px-14 lg:pt-12">
        <div className="w-full max-w-md animate-rise">
          <div className="mb-7 flex items-center gap-3 sm:gap-5">
            <Avatar avatar="moss" size={88} priority />
            <SpeechBubble className="min-w-0 text-[1rem]">{says}</SpeechBubble>
          </div>
          <h1 className="display text-[2.375rem] sm:text-[3rem]">{title}</h1>
          {intro && <div className="mt-3 text-bark">{intro}</div>}
          <div className="mt-7">{children}</div>
        </div>
      </main>
    </div>
  )
}
