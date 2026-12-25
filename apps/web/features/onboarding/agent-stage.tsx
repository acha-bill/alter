'use client'

import { useEffect, useRef, useState, type ComponentProps, type ReactNode } from 'react'
import { cx, Scene, SpeechBubble } from '@/components'
import { useAgent } from '@/features/agent/data'
import type { HomeStage } from '@/features/agent/home-stage'
import { Puppet, useMoment } from '@/features/agent/puppet'
import styles from './stage.module.css'

/** The walk past Town Square on the island painting. The map and
 * this decorative line move together, independently of the agent and bubble. */
function IslandPath() {
  return (
    <svg aria-hidden="true" viewBox="0 0 5796 6624" className={styles.path}>
      <path d="M2460 3809 C2700 3790 2820 3924 3040 3924 S3330 3840 3570 3839" fill="none" stroke="var(--color-clay-700)" strokeWidth="21" strokeLinecap="round" strokeDasharray="9 53" />
      <circle cx="2460" cy="3809" r="32" fill="var(--color-paper)" stroke="var(--color-clay-700)" strokeWidth="5" />
      <g transform="translate(3570 3839) scale(3.5)">
        <g className={styles.pin}>
          <path d="M0 0 C-5 -7 -24 -23 -24 -39 A24 24 0 1 1 24 -39 C24 -23 5 -7 0 0Z" fill="var(--color-clay-500)" stroke="var(--color-paper)" strokeWidth="5" strokeLinejoin="round" />
          <circle cy="-39" r="8" fill="var(--color-paper)" />
        </g>
      </g>
    </svg>
  )
}

/** Only the map can crop. The canvas needs its entire square for movement. */
export function OnboardingStage({ avatar, accent, motion, alt, aside = 'left', scale = 0.76, className, children, opening }: ComponentProps<typeof HomeStage> & { opening?: boolean }) {
  const slot = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState(0)
  useEffect(() => {
    const element = slot.current
    if (!element || !element.parentElement) return
    const stage = element.parentElement
    const observer = new ResizeObserver(() => {
      setSize(Math.floor(Math.min(element.clientWidth * 0.84, element.clientHeight * 0.84, stage.clientHeight * scale, 480)))
    })
    observer.observe(element)
    observer.observe(stage)
    return () => observer.disconnect()
  }, [scale])

  return (
    <div className={cx(styles.stage, aside === 'right' && 'max-lg:flex-row-reverse', className)}>
      <Scene scene="world" zoom={2.15} focus={{ x: 0.522, y: 0.613 }} sizes="(min-width: 1024px) 80vw, 100vw" priority className="-z-10">
        {opening && <IslandPath />}
      </Scene>
      <div ref={slot} className={styles.slot}>
        {size > 0 && (
          <div className="absolute inset-x-0 bottom-0 flex justify-center">
            <Puppet avatar={avatar} accent={accent} motion={motion} size={size} alt={alt} />
          </div>
        )}
      </div>
      {children && <div className={styles.speech}>{children}</div>}
    </div>
  )
}

export function GuideStage({ says, opening, compact }: { says: ReactNode; opening?: boolean; compact?: boolean }) {
  const motion = useMoment(says, opening ? 'greet' : 'talk', 1800)
  return (
    <OnboardingStage className={compact ? styles.compact : undefined} avatar="moss" accent="default" motion={motion} alt="Pip, your guide" opening={opening}>
      <Words name={opening ? undefined : 'Pip'}>{says}</Words>
    </OnboardingStage>
  )
}

export function Words({ name, children }: { name?: string; children: ReactNode }) {
  return (
    <SpeechBubble speaker={name} tail="bottom" className="animate-pop @min-[18rem]:max-lg:[&>span]:bottom-5 @min-[18rem]:max-lg:[&>span]:-left-2 lg:[&>span]:left-1/2 max-lg:px-4 max-lg:py-3 max-lg:text-[1rem] lg:text-[1.1875rem]">
      {children}
    </SpeechBubble>
  )
}

export function AgentStage({ says, compact }: { says: ReactNode; compact?: boolean }) {
  const { data: agent } = useAgent()
  const motion = useMoment(says, 'talk', 2000)
  if (!agent) return <div className="absolute inset-0 bg-sea-300" />
  return (
    <OnboardingStage className={compact ? styles.compact : undefined} avatar={agent.avatar_id} accent={agent.accent} motion={motion} alt={`${agent.name}, your agent`}>
      <Words name={agent.name}>{says}</Words>
    </OnboardingStage>
  )
}
