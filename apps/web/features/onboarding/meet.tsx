'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button } from '@/components'
import { useAgent, usePersonality, type Catalog } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { HomeStage } from '@/features/agent/home-stage'
import { avatarFor, lookFrom, nameProblem, startingLook, tidyName, wearing, type Look } from '@/features/agent/look'
import { LookPanel, NamePanel, PersonalityPanel, SaveProblem, useVoice, VoiceBubble } from '@/features/agent/look-panels'
import { useMoment } from '@/features/agent/puppet'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { finishStep, useFlow, useKeepMe } from './flow'
import { Frame } from './frame'

type Part = 'personality' | 'look' | 'name'
type Draft = Look & { picked?: boolean }

/** Three short screens over one draft: how it talks, how it looks, what it is called. */
export function Meet({ part, catalog }: { part: Part; catalog: Catalog }) {
  const { me, go } = useFlow()
  const client = useQueryClient()
  const keep = useKeepMe()
  const { data: agent } = useAgent()
  const { data: result } = usePersonality()
  const [draft, setDraft] = useDraft<Draft>(`${me.id}.look`)
  const [tried, setTried] = useState(false)
  const recommendations = result?.recommendations ?? []
  const look: Draft = draft ?? (agent ? { ...lookFrom(agent, catalog), picked: true } : startingLook(recommendations[0]?.personality_id ?? catalog.personalities[0]!.id, catalog))
  const voice = useVoice(look, catalog)
  const motion = useMoment(`${part}/${look.avatar_id}/${look.personality_id}`, part === 'personality' ? 'talk' : 'greet', 2600)

  const save = useMutation({
    mutationFn: async () => {
      const { avatar_id, accent, accessory, personality_id } = look
      client.setQueryData(keys.agent, await call(api.PUT('/v1/agent', { body: { name: tidyName(look.name), avatar_id, accent, accessory, personality_id } })))
      return finishStep('agent')
    },
    onSuccess: (next) => {
      setDraft(null)
      keep(next)
      go('about')
    },
  })

  const problem = nameProblem(look.name)
  const submit = () => {
    setTried(true)
    if (!problem) save.mutate()
  }
  const avatar = catalog.avatars.find(({ id }) => id === look.avatar_id)
  const stage = (
    <HomeStage aside="left" avatar={look.avatar_id} accent={look.accent} motion={motion} alt={`Your agent: ${avatar?.description ?? 'an agent'}`} scale={0.66}>
      <div className="absolute max-lg:top-3 max-[23rem]:top-[4.25rem] max-lg:right-3 max-lg:w-[56%] lg:inset-x-10 lg:top-28 lg:mx-auto lg:max-w-md">
        <VoiceBubble voice={voice} mode={part === 'name' ? 'hello' : 'example'} tail="bottom" />
      </div>
    </HomeStage>
  )

  if (part === 'personality') {
    return (
      <Frame
        title="Meet your agent"
        intro={result?.enough_information ? 'Start with how it talks to you. The first one fits your answers best.' : 'Start with how it talks to you.'}
        stage={stage} stageHeight="high" pinned
        footer={<Button size="lg" block next="Next: how it looks. A personality changes how your agent talks, never what it is allowed to do." onClick={() => { setDraft(look); go('look') }}>Choose {catalog.personalities.find(({ id }) => id === look.personality_id)?.name}</Button>}
      >
        <PersonalityPanel
          look={look} onChange={setDraft} catalog={catalog} recommendations={recommendations}
          keepLook={(personality_id) => (look.picked ? { ...look, personality_id } : { ...look, ...wearing(avatarFor(personality_id, catalog), catalog), personality_id })}
        />
      </Frame>
    )
  }
  if (part === 'look') {
    return (
      <Frame
        title="Choose its look"
        intro={look.picked ? undefined : 'We paired this look with the personality you chose. It is only a suggestion.'}
        stage={stage} stageHeight="high" pinned
        footer={<Button size="lg" block next="Next: give it a name." onClick={() => { setDraft({ ...look, picked: true }); go('name') }}>Keep this look</Button>}
      >
        <LookPanel look={look} onChange={(next) => setDraft({ ...next, picked: true })} catalog={catalog} />
      </Frame>
    )
  }
  return (
    <form noValidate onSubmit={(event) => { event.preventDefault(); submit() }}>
      <Frame
        title="What will you call it?"
        intro="It has no name yet. That part is yours."
        stage={stage} stageHeight="high" pinned
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Bringing your agent home" next="Creates your agent. It stays at home until you send it out.">
              {problem ? 'Create my agent' : `Create ${tidyName(look.name)}`}
            </Button>
          </div>
        }
      >
        <NamePanel look={look} onChange={setDraft} error={tried ? problem : undefined} />
      </Frame>
    </form>
  )
}
