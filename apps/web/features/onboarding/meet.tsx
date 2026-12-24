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
import { finishStep, useFlow, useKeepMe } from './flow'
import { Frame } from './frame'

type Part = 'look' | 'name'

/** Appearance and name belong to the agent. Each search keeps its own voice. */
export function Meet({ part, catalog }: { part: Part; catalog: Catalog }) {
  const { me, go, goal } = useFlow()
  const client = useQueryClient()
  const keep = useKeepMe()
  const { data: agent } = useAgent()
  const [draft, setDraft] = useDraft<Look>(`${me.id}.look`)
  const [tried, setTried] = useState(false)
  const look: Look = draft ?? (agent ? lookFrom(agent, catalog) : { ...startingLook('warm_encourager', catalog), name: 'Pip' })
  const voice = useVoice(look, catalog)
  const motion = useMoment(`${part}/${look.avatar_id}/${look.personality_id}`, 'greet', 2600)

  const save = useMutation({
    mutationFn: async () => {
      const { avatar_id, accent, accessory, personality_id } = look
      client.setQueryData(keys.agent, await call(api.PUT('/v1/agent', { body: { name: tidyName(look.name), avatar_id, accent, accessory, personality_id } })))
      await finishStep('agent')
      return finishStep('privacy')
    },
    onSuccess: (next) => {
      setDraft(null)
      keep(next)
      go('intention')
    },
  })

  const problem = nameProblem(look.name)
  const submit = () => {
    setTried(true)
    if (!problem) save.mutate()
  }
  const avatar = catalog.avatars.find(({ id }) => id === look.avatar_id)
  const stage = (
    <OnboardingStage aside="left" avatar={look.avatar_id} accent={look.accent} motion={motion} alt={`Your agent: ${avatar?.description ?? 'an agent'}`} scale={0.66}>
      <VoiceBubble voice={voice} mode={part === 'name' ? 'hello' : 'example'} tail="bottom" />
    </OnboardingStage>
  )

  if (part === 'look') {
    return (
      <Frame
        title="Meet your agent"
        intro="Choose an appearance for your agent. You can change it later."
        stage={stage} stageHeight="high" pinned
        footer={<Button size="lg" block onClick={() => { setDraft(look); go('name') }}>Keep this look</Button>}
      >
        <LookPanel look={look} onChange={setDraft} catalog={catalog} />
      </Frame>
    )
  }
  return (
    <form noValidate onSubmit={(event) => { event.preventDefault(); submit() }}>
      <Frame
        title="What will you call it?"
        intro="This is how your agent will greet you in private. Each intention keeps its own conversation style."
        stage={stage} stageHeight="high" pinned
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Saving your agent">
              {goal?.part === 'skip' ? 'Review my agent' : 'Review my plan'}
            </Button>
          </div>
        }
      >
        <NamePanel look={look} onChange={setDraft} error={tried ? problem : undefined} />
      </Frame>
    </form>
  )
}
