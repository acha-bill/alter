'use client'

import type { ReactNode } from 'react'
import { SpeechBubble } from '@/components'
import { useAgent } from '@/features/agent/data'
import { HomeStage } from '@/features/agent/home-stage'
import { useMoment } from '@/features/agent/puppet'

/** The member's own agent at home, saying what this screen is for. */
export function AgentStage({ says }: { says: ReactNode }) {
  const { data: agent } = useAgent()
  const motion = useMoment('arrived', 'talk', 2600)
  if (!agent) return <div className="absolute inset-0 bg-[#e9c9a0]" />
  return (
    <HomeStage aside="right" avatar={agent.avatar_id} accent={agent.accent} motion={motion} alt={`${agent.name}, your agent`} scale={0.7}>
      <div className="absolute max-lg:top-[4.25rem] max-lg:left-3 max-lg:w-[62%] lg:inset-x-10 lg:top-28 lg:mx-auto lg:max-w-md">
        <SpeechBubble speaker={<span className="max-lg:sr-only">{agent.name}</span>} tail="bottom-right" className="animate-pop max-lg:px-4 max-lg:py-3 max-lg:text-[0.9375rem] lg:text-[1.1875rem]">{says}</SpeechBubble>
      </div>
    </HomeStage>
  )
}
