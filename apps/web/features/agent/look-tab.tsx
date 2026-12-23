'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ChoiceGroup, ErrorState, Loading, Skeleton, useToast } from '@/components'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useAgent, useCatalog, usePersonality, type Agent } from './data'
import { lookFrom, nameProblem, tidyName, type Look } from './look'
import { LookPanel, NamePanel, PersonalityPanel, SaveProblem, useVoice, VoiceBubble } from './look-panels'

type Autonomy = Schemas['Autonomy']
export type Edit = Look & { autonomy: Autonomy }

const freedoms: { value: Autonomy; label: string; description: string }[] = [
  { value: 'selective', label: 'Selective', description: 'Only strong matches for what you asked. No surprises.' },
  { value: 'balanced', label: 'Balanced', description: 'Good matches, and now and then someone you did not ask for.' },
  { value: 'exploratory', label: 'Exploratory', description: 'More people, including less obvious ones. Expect more that do not fit.' },
]

const same = (a: Edit, b: Edit) => (Object.keys(a) as (keyof Edit)[]).every((key) => a[key] === b[key])

/** Changes show in the room at once and are kept only when saved. */
export function LookTab({ agent, edit, onEdit }: { agent: Agent; edit: Edit | null; onEdit: (edit: Edit | null) => void }) {
  const client = useQueryClient()
  const toast = useToast()
  const catalog = useCatalog()
  const { data: result } = usePersonality()
  const { refetch } = useAgent()
  const [tried, setTried] = useState(false)
  const saved: Edit | null = catalog.data ? { ...lookFrom(agent, catalog.data), autonomy: agent.autonomy ?? 'balanced' } : null
  const now = edit ?? saved
  const voice = useVoice(now ?? { avatar_id: agent.avatar_id, accent: 'default', accessory: 'none', personality_id: agent.personality_id, name: agent.name }, catalog.data)
  const save = useMutation({
    mutationFn: ({ name, ...look }: Edit) => call(api.PUT('/v1/agent', { body: { ...look, name: tidyName(name), home_theme: agent.home_theme } })),
    onSuccess: (next) => {
      client.setQueryData(keys.agent, next)
      void client.invalidateQueries({ queryKey: keys.world })
      onEdit(null)
      toast({ tone: 'done', message: `Saved. ${next.name} looks and sounds this way everywhere now.` })
    },
    onError: () => void refetch(),
  })
  if (catalog.isError && !catalog.data) return <ErrorState error={catalog.error} onRetry={() => void catalog.refetch()} />
  if (!catalog.data || !now || !saved) return <Loading label="Loading looks and personalities" className="space-y-3 px-5 sm:px-8"><Skeleton className="h-24" /><Skeleton className="h-60" /></Loading>
  const change = (look: Look) => {
    const next = { ...now, ...look }
    onEdit(same(next, saved) ? null : next)
  }
  const problem = nameProblem(now.name)
  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        setTried(true)
        if (edit && !problem) save.mutate(edit)
      }}
    >
      <div className="mx-auto max-w-2xl space-y-11 px-5 pb-10 sm:px-8">
        <p className="text-bark">Try anything. The picture and the voice change at once, and nothing is kept until you save.</p>
        <NamePanel look={now} onChange={change} error={tried ? problem : undefined} hint="Other members see this name next to yours." />
        <section>
          <h2 className="display text-[1.75rem]">Look</h2>
          <div className="mt-4"><LookPanel look={now} onChange={change} catalog={catalog.data} /></div>
        </section>
        <section>
          <h2 className="display text-[1.75rem]">Personality</h2>
          <p className="mt-1 mb-4 text-bark">Changes how it talks to you, never what it is allowed to do.</p>
          <VoiceBubble voice={voice} mode="example" tail="none" className="mb-5" />
          <PersonalityPanel look={now} onChange={change} catalog={catalog.data} recommendations={result?.recommendations} />
        </section>
        <section>
          <h2 className="display text-[1.75rem]">How freely it looks</h2>
          <ChoiceGroup className="mt-4" legend="Which people should it bring you?" value={now.autonomy} onChange={(autonomy) => change({ ...now, autonomy } as Edit)} options={freedoms} />
        </section>
      </div>
      {edit && (
        <div className="sticky bottom-0 z-10 -mb-[var(--shell-bottom)] animate-sheet border-t border-ink/10 bg-paper/95 px-5 pt-3.5 pb-[calc(var(--shell-bottom)+0.875rem)] backdrop-blur-sm sm:px-8">
          <div className="mx-auto max-w-2xl space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <div className="flex flex-wrap gap-2.5">
              <Button type="submit" busy={save.isPending} busyLabel="Saving">Save changes</Button>
              <Button variant="secondary" onClick={() => { save.reset(); setTried(false); onEdit(null) }}>Undo changes</Button>
            </div>
          </div>
        </div>
      )}
    </form>
  )
}
