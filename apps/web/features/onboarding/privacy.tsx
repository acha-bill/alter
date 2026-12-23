'use client'

import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ChoiceGroup, ErrorState, Icon, Loading, Skeleton } from '@/components'
import { useDraft } from '@/features/agent/draft'
import type { Draft } from './intention'
import { useAgent } from '@/features/agent/data'
import { SaveProblem } from '@/features/agent/look-panels'
import { KINDS, levelOf, LEVELS, visibilityOf, type Memory, type Visibility } from '@/features/memories/copy'
import { changeMemory, useMemories } from '@/features/memories/data'
import { HeardExample } from '@/features/memories/heard'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { AgentStage } from './agent-stage'
import { useFinish, useFlow } from './flow'
import { Frame } from './frame'

export function Privacy() {
  const { me, go } = useFlow()
  const { data: agent } = useAgent()
  const memories = useMemories()
  const [idea] = useDraft<Draft>(`${me.id}.intention`)
  const finish = useFinish('privacy', 'intention')
  const [saving, setSaving] = useState(0)
  const name = agent?.name ?? 'your agent'
  const groups = KINDS.map((kind) => ({ ...kind, items: (memories.data?.items ?? []).filter(({ category }) => category === kind.id) })).filter(({ items }) => items.length)
  return (
    <Frame
      title={`What may ${name} say about you?`}
      intro={`${name} talks to other people’s agents. For each kind of fact, choose what they may hear. Each tap saves at once.`}
      stage={<AgentStage says="I only say what you allow here." />}
      footer={
        <div className="space-y-3">
          <SaveProblem message={finish.error ? errorMessage(finish.error) : undefined} />
          <Button size="lg" block busy={finish.isPending || saving > 0} busyLabel="Saving" next={idea?.text ? 'Next, review your idea. I’ll wait for your approval.' : 'Next, tell me who you want to meet.'} onClick={() => finish.mutate()}>Keep these settings</Button>
        </div>
      }
    >
      {memories.isError && !memories.data ? <ErrorState error={memories.error} onRetry={() => void memories.refetch()} /> : !memories.data ? (
        <Loading label="Loading what your agent knows" className="space-y-4"><Skeleton className="h-64" /><Skeleton className="h-64" /></Loading>
      ) : (
        <div className="space-y-12">
          <section aria-labelledby="always" className="rounded-lg bg-moss-100 px-5 py-4">
            <h2 id="always" className="flex items-center gap-2 font-bold"><Icon name="lock" size={20} />Never shared, whatever you choose</h2>
            <p className="mt-1 leading-snug">Your email and your conversations with {name}. Your photo appears only after you and someone else both agree to meet.</p>
          </section>
          {groups.length ? groups.map(({ id, label, asks, items }) => (
            <Group key={id} label={label} asks={asks} items={items} you={me.first_name} onSaving={(on) => setSaving((count) => count + (on ? 1 : -1))} />
          )) : (
            <section>
              <h2 className="display text-[1.625rem]">{name} knows nothing about you yet</h2>
              <p className="mt-2 mb-4 text-bark">So there is nothing to decide. Everything you tell it later starts out unshared.</p>
              <Button variant="secondary" onClick={() => go('about')}>Go back and add something</Button>
            </section>
          )}
        </div>
      )}
    </Frame>
  )
}

function Group({ label, asks, items, you, onSaving }: { label: string; asks: string; items: Memory[]; you: string; onSaving: (on: boolean) => void }) {
  const client = useQueryClient()
  const [wanted, setWanted] = useState<Visibility | null>(null)
  const [problem, setProblem] = useState<{ level: Visibility; message: string }>()
  const saved = items.every((item) => visibilityOf(item) === visibilityOf(items[0]!)) ? visibilityOf(items[0]!) : null
  const shown = wanted ?? saved

  async function choose(level: Visibility) {
    if (wanted) return
    setWanted(level)
    setProblem(undefined)
    onSaving(true)
    try {
      await Promise.all(items.filter(({ visibility }) => visibility !== level).map(({ id }) => changeMemory(id, { visibility: level })))
    } catch (error) {
      setProblem({ level, message: errorMessage(error) })
    }
    // Some may have been saved before one failed: show what is really stored.
    await client.invalidateQueries({ queryKey: keys.memories })
    setWanted(null)
    onSaving(false)
  }

  return (
    <section>
      <h2 className="display text-[1.625rem]">{label}</h2>
      <ul className="mt-2 mb-4 space-y-1">
        {items.map(({ id, body }) => <li key={id} className="flex gap-2.5 leading-snug"><span aria-hidden="true" className="mt-2 size-1.5 shrink-0 rounded-full bg-clay-500" />{body}</li>)}
      </ul>
      <ChoiceGroup
        legend={`Who may hear this: ${label}`} hideLegend
        className="sm:[&>div]:grid-cols-2"
        value={shown}
        onChange={(level) => void choose(level)}
        options={LEVELS.map(({ value, label: name, means }) => ({ value, label: name, description: means }))}
      />
      {shown ? <HeardExample asks={asks} fact={items[0]!.body} level={levelOf(shown)} you={you} className="mt-4" /> : <p className="mt-3 text-bark">These facts have different settings. Tap one to use it for all of them.</p>}
      {problem && <SaveProblem className="mt-3" message={`Not everything was changed to ${levelOf(problem.level).label}. ${problem.message}`} />}
    </section>
  )
}
