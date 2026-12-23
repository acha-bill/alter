'use client'

import Link from 'next/link'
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

export function Sharing({ me }: { me: Me }) {
  const agent = useMyAgent()
  const memories = useMemories()
  if (memories.isError) return <ErrorState error={memories.error} onRetry={() => void memories.refetch()} />
  if (!memories.data) return <Loading label="Loading your sharing choices" className="space-y-3"><Skeleton className="h-24" /><Skeleton className="h-24" /></Loading>

  const items = memories.data.items
  const place = items.find(item => item.key === 'identity.area')
  const summary = items.find(item => item.key === 'personality.summary')
  const interests = items.filter(item => item.category === 'interests' && item.source === 'onboarding')
  const times = items.filter(item => item.category === 'availability' && item.source === 'onboarding')

  return (
    <>
      <AgentSays agent={agent}>I’ll use these details to find things you have in common. Turn one off and I’ll stop sharing it with other agents.</AgentSays>
      <Part title="Location">
        {place && me.area_label ? <>
          <Detail item={place} label="Share my location" text={me.area_label} />
          <p className="text-[0.9375rem] text-bark">Turning this off hides your location and distance. Nearby searches can still use your city centre.</p>
        </> : <p className="text-bark">You haven’t chosen a location to share.</p>}
        <Link href="/settings/area" className="link inline-flex min-h-11 items-center font-bold">{me.area_label ? 'Edit my location' : 'Add a location'}</Link>
      </Part>
      {!!interests.length && <Part title="Interests">
        {interests.map(item => <Detail key={item.id} item={item} label={`Share ${interestFrom(item.body)}`} />)}
      </Part>}
      {!!times.length && <Part title="When I’m free">
        {times.map(item => <Detail key={item.id} item={item} label={`Share ${slotFrom(item.body) ?? item.body}`} />)}
      </Part>}
      {summary && <Part title="Personality">
        <Detail item={summary} label="Share my description" text={summary.body} />
      </Part>}
      <Part title="More choices">
        <p className="text-bark">In Memories, you can ask your agent to check with you first or set different rules for specific searches.</p>
        <Link href="/agent?tab=memories" className="link inline-flex min-h-11 items-center font-bold">What your agent may share</Link>
      </Part>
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
