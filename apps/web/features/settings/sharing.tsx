'use client'

import Link from 'next/link'
import { useState } from 'react'
import { HearingSheet } from '@/features/memories/hearing-sheet'
import { MemorySheet } from '@/features/memories/memory-sheet'
import { Button, ErrorState, Loading, Skeleton } from '@/components'
import { useMyAgent } from '@/features/intentions/api'
import { AgentSays } from '@/features/intentions/parts'
import { levelOf, visibilityOf, type Memory } from '@/features/memories/copy'
import { useMemories, useMemoryActions } from '@/features/memories/data'
import { interestFrom, slotFrom } from '@/features/onboarding/facts'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { Part } from './sections'
import { Switch } from './switch'

function interestLabel(body: string) {
  // Talk can record a different verb from the one used at onboarding.
  return interestFrom(body.replace(/^(?:Loves|Interested in|Plays) /i, 'Enjoys '))
}

export function Sharing({ me }: { me: Me }) {
  const agent = useMyAgent()
  const [preview, setPreview] = useState(false)
  const [editing, setEditing] = useState<string>()
  const memories = useMemories()
  if (memories.isError) return <ErrorState error={memories.error} onRetry={() => void memories.refetch()} />
  if (!memories.data) return <Loading label="Loading your sharing choices" className="space-y-3"><Skeleton className="h-24" /><Skeleton className="h-24" /></Loading>

  const items = memories.data.items
  const details = items.filter(item => item.category !== 'interests')
  const selected = details.find(item => item.id === editing)
  const place = items.find(item => item.key === 'identity.area')
  const summary = items.find(item => item.key === 'personality.summary')
  const interests = items.filter(item => item.category === 'interests')
  const times = items.filter(item => item.category === 'availability' && item.source === 'onboarding')

  return (
    <>
      <AgentSays agent={agent}>I’ll use these details to find things you have in common. Turn one off and I’ll stop sharing it with other agents.</AgentSays>
      <Part title="Location">
        {place && me.area_label ? <>
          <Detail item={place} label="Share my location" text={me.area_label} />
          <p className="text-[0.9375rem] text-bark">Turning this off hides your location and distance. Your agent still looks for people around the place you chose.</p>
        </> : <p className="text-bark">You haven’t chosen a location to share.</p>}
        <Link href="/settings/area" className="link inline-flex min-h-11 items-center font-bold">{me.area_label ? 'Edit my location' : 'Add a location'}</Link>
      </Part>
      {!!interests.length && <Part title="Interests">
        {interests.map(item => <Detail key={item.id} item={item} label={`Share ${interestLabel(item.body)}`} />)}
        <Link href="/agent?tab=interests" className="link inline-flex min-h-11 items-center font-bold">Edit interests</Link>
      </Part>}
      {!!times.length && <Part title="When I’m free">
        {times.map(item => <Detail key={item.id} item={item} label={`Share ${slotFrom(item.body) ?? item.body}`} />)}
      </Part>}
      {summary && <Part title="Personality">
        <Detail item={summary} label="Share my description" text={summary.body} />
      </Part>}
      <Part title="Sharing by goal">
        <p className="text-bark">See what {agent.name} can say or use privately for each kind of search. You can set different rules for each one.</p>
        <Button variant="secondary" onClick={() => setPreview(true)}>What other agents can hear</Button>
      </Part>
      {!!details.length && <details>
        <summary className="min-h-11 cursor-pointer py-3 font-bold">Edit or remove saved details</summary>
        <p className="text-bark">Choose a detail to correct it, change who can hear it or ask {agent.name} to forget it.</p>
        <ul className="divide-y divide-ink/15">
          {details.map(item => <li key={item.id}>
            <button type="button" className="flex w-full items-center justify-between gap-3 py-3 text-left" onClick={() => setEditing(item.id)}>
              <span className="min-w-0 [overflow-wrap:anywhere]">{item.body}<span className="block text-sm text-bark">{levelOf(visibilityOf(item)).label}</span></span>
              <span className="link font-bold">Edit</span>
            </button>
          </li>)}
        </ul>
      </details>}
      {selected && <MemorySheet memory={selected} agentName={agent.name} you={me.first_name} onClose={() => setEditing(undefined)} />}
      {preview && <HearingSheet kinds={[...new Set(items.map(item => item.category))]} agentName={agent.name} onClose={() => setPreview(false)} />}
    </>
  )
}

function Detail({ item, label, text }: { item: Memory; label: string; text?: string }) {
  const { change } = useMemoryActions()
  const level = (change.isPending && change.variables.visibility) || visibilityOf(item)
  const custom = level !== 'shareable' && level !== 'restricted'
  const save = (on: boolean) => change.mutate({ id: item.id, visibility: on ? 'shareable' : 'restricted' })
  return (
    <div className="space-y-1 [overflow-wrap:anywhere]">
      <Switch label={label} description={custom ? [text, levelOf(level).means].filter(Boolean).join(' · ') : text}
        checked={level === 'shareable'} busy={change.isPending} onChange={save} />
      {custom && <Button variant="quiet" onClick={() => save(false)}>Block sharing for all searches</Button>}
      {!change.isIdle && <Saved save={change} onRetry={() => save(change.variables?.visibility === 'shareable')} />}
    </div>
  )
}
