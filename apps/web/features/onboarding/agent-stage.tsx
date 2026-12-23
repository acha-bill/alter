'use client'

import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from 'react'
import { cx, Scene, SpeechBubble } from '@/components'
import { useAgent } from '@/features/agent/data'
import type { HomeStage } from '@/features/agent/home-stage'
import { Puppet, useMoment } from '@/features/agent/puppet'

/** Only the room is cropped to fill the stage. Both the speaker and the words
 * occupy their own space, including when the member enlarges the text. */
export function OnboardingStage({ avatar, accent, motion, alt, aside = 'left', scale = 0.7, className, children }: ComponentProps<typeof HomeStage>) {
  const slot = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState(0)
  const [portrait, setPortrait] = useState(false)
  useEffect(() => {
    const element = slot.current
    if (!element || !element.parentElement) return
    const stage = element.parentElement
    const observer = new ResizeObserver(() => {
      // The sprite sheet reserves 16% of its square for movement.
      setSize(Math.floor(Math.min(element.clientWidth * 0.84, element.clientHeight * 0.84, stage.clientHeight * scale, 480)))
      setPortrait(stage.clientHeight > stage.clientWidth * 1.15)
    })
    observer.observe(element)
    observer.observe(stage)
    return () => observer.disconnect()
  }, [scale])

  return (
    <div className={cx('relative isolate flex min-h-[inherit] items-stretch justify-center gap-3 bg-[#e9c9a0] px-3 pt-2 pb-6 @max-[18rem]:flex-col-reverse @max-[18rem]:gap-0 sm:px-8 lg:flex-col lg:gap-0 lg:pt-24 lg:pb-[16dvh]', aside === 'right' && 'max-lg:flex-row-reverse', className)}>
      <Scene scene={portrait ? 'homePortrait' : 'home'} focus={{ x: 0.52, y: 0.68 }} sizes="(min-width: 1024px) 47vw, 100vw" priority className="-z-10 bg-transparent" />
      <div ref={slot} className="relative w-[38%] max-w-52 shrink-0 @max-[18rem]:h-[112px] @max-[18rem]:self-center lg:order-last lg:min-h-40 lg:w-full lg:max-w-none lg:flex-1">
        {size > 0 && (
          <div className="absolute inset-x-0 bottom-0 flex justify-center">
            <Puppet avatar={avatar} accent={accent} motion={motion} size={size} alt={alt} />
          </div>
        )}
      </div>
      {children && <div className="min-w-0 max-w-md flex-1 self-center py-3 lg:mx-auto lg:mt-auto lg:flex-none lg:pt-[4dvh]">{children}</div>}
    </div>
  )
}

/** Pip introduces the service before the member has chosen an agent. */
export function GuideStage({ says }: { says: ReactNode }) {
  const motion = useMoment(says, 'talk', 1800)
  return (
    <OnboardingStage avatar="moss" accent="default" motion={motion} alt="Pip, your guide">
      <Words name="Pip">{says}</Words>
    </OnboardingStage>
  )
}

function Words({ name, children }: { name: string; children: ReactNode }) {
  return (
    <SpeechBubble speaker={name} tail="bottom" className="animate-pop @min-[18rem]:max-lg:[&>span]:bottom-5 @min-[18rem]:max-lg:[&>span]:-left-2 lg:[&>span]:left-1/2 max-lg:px-4 max-lg:py-3 max-lg:text-[0.9375rem] lg:text-[1.1875rem]">
      {children}
    </SpeechBubble>
  )
}

export function AgentStage({ says }: { says: ReactNode }) {
  const { data: agent } = useAgent()
  const motion = useMoment('arrived', 'talk', 2600)
  if (!agent) return <div className="absolute inset-0 bg-[#e9c9a0]" />
  return (
    <OnboardingStage avatar={agent.avatar_id} accent={agent.accent} motion={motion} alt={`${agent.name}, your agent`}>
      <Words name={agent.name}>{says}</Words>
    </OnboardingStage>
  )
}
