'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { OnboardingStage } from './agent-stage'
import { lookFrom, nameProblem, startingLook, tidyName, type Look } from '@/features/agent/look'
import { LookPanel, NamePanel, SaveProblem, useVoice, VoiceBubble } from '@/features/agent/look-panels'
import { useMoment } from '@/features/agent/puppet'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useFlow } from './flow'
import { Frame } from './frame'

/** An optional stop on the way out: a name and an appearance, with the agent reacting live. */
export function Meet({ catalog }: { catalog: Catalog }) {
  const { me, go } = useFlow()
  const client = useQueryClient()
  const { data: agent } = useAgent()
  const [draft, setDraft] = useDraft<Look>(`${me.id}.look`)
  const [tried, setTried] = useState(false)
  const look: Look = draft ?? (agent ? lookFrom(agent, catalog) : { ...startingLook('warm_encourager', catalog), name: 'Pip' })
  const voice = useVoice(look, catalog)
  const motion = useMoment(`${look.avatar_id}/${look.personality_id}`, 'greet', 2600)

  const save = useMutation({
    mutationFn: () => {
      const { avatar_id, accent, accessory, personality_id } = look
      return call(api.PUT('/v1/agent', { body: { name: tidyName(look.name), avatar_id, accent, accessory, personality_id } }))
    },
    onSuccess: (saved) => {
      client.setQueryData(keys.agent, saved)
      setDraft(null)
      go('intention')
    },
  })

  const problem = nameProblem(look.name)
  const avatar = catalog.avatars.find(({ id }) => id === look.avatar_id)
  return (
    <form noValidate onSubmit={(event) => {
      event.preventDefault()
      setTried(true)
      if (!problem) save.mutate()
    }}>
      <Frame
        title="Make your agent yours"
        intro="Pick a name and a look. They change nothing about who it finds, and you can swap them at any time."
        stage={
          <OnboardingStage aside="left" avatar={look.avatar_id} accent={look.accent} motion={motion} alt={`Your agent: ${avatar?.description ?? 'an agent'}`} scale={0.66}>
            <VoiceBubble voice={voice} mode="hello" tail="bottom" />
          </OnboardingStage>
        }
        stageHeight="high" pinned
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Saving your agent">Save and see the plan</Button>
          </div>
        }
      >
        <div className="space-y-7">
          <NamePanel look={look} onChange={setDraft} error={tried ? problem : undefined} hint="Other members see this name next to yours." />
          <LookPanel look={look} onChange={setDraft} catalog={catalog} />
        </div>
      </Frame>
    </form>
  )
}
