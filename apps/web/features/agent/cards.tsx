'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import { Button, ButtonLink, ConfirmAction, Icon, Skeleton } from '@/components'
import { needsReview } from '@/features/intentions/approach'
import { ApproachSummary } from '@/features/intentions/approach-editor'
import { CapacityReached } from '@/features/intentions/capacity'
import { levelOf, visibilityOf } from '@/features/memories/copy'
import { useMemories, useMemoryActions } from '@/features/memories/data'
import { api, call } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { orNull, useCatalog, type Agent, type AgentMessage } from './data'
import { DraftSummary } from './draft-summary'
import { SaveProblem } from './look-panels'
import { startIntention } from './start-intention'

const box = 'rounded-lg bg-paper px-5 py-4 leading-snug shadow-clay ring-1 ring-ink/10'
const statuses = { draft: 'Draft. Not started.', active: 'Looking now', needs_input: 'Needs an answer from you', paused: 'Paused', completed: 'Finished', cancelled: 'Cancelled', expired: 'Ended' }

/** What a reply is about: something to confirm, check or open. */
export function MessageCard({ card, agent, onMemory }: { card: NonNullable<AgentMessage['card']>; agent: Agent; onMemory: (id: string) => void }) {
  if (card.type === 'intention_draft' || card.type === 'intention') return <IntentionCard id={card.id} agent={agent} />
  if (card.type === 'memory') return <MemoryCard id={card.id} agent={agent} onMemory={onMemory} />
  if (card.type === 'reminder') return <p className={box}><strong>Reminder set.</strong> You get a notification when it is time.</p>
  const [href, label] = card.type === 'discovery' ? [`/discoveries/${card.id}`, 'Open this discovery'] : [`/groups/${card.id}`, 'Open this group']
  return <Link href={href} className={`${box} flex items-center justify-between gap-3 font-bold hover:bg-white`}>{label}<Icon name="forward" size={20} /></Link>
}

function IntentionCard({ id, agent }: { id: string; agent: Agent }) {
  const client = useQueryClient()
  const { data: catalog } = useCatalog()
  const intention = useQuery({ queryKey: [...keys.intentions, id], queryFn: ({ signal }) => orNull(call(api.GET('/v1/intentions/{id}', { params: { path: { id } }, signal }))) })
  const start = useMutation({
    mutationFn: () => startIntention(id),
    onSuccess: (started) => {
      client.setQueryData([...keys.intentions, id], started)
      for (const key of [keys.intentions, keys.world]) void client.invalidateQueries({ queryKey: key })
    },
  })
  if (intention.isPending) return <Skeleton className="h-24" />
  if (intention.isError) return <p className={box}>This search did not load. <button type="button" className="link font-bold" onClick={() => void intention.refetch()}>Try again</button></p>
  if (!intention.data) return <p className={box}>This search was deleted.</p>
  const found = intention.data
  const category = catalog?.categories.find((item) => item.id === found.category)
  if (found.status !== 'draft') {
    return (
      <Link href={`/intentions/${id}`} className={`${box} flex items-center justify-between gap-3 hover:bg-white`}>
        <span><strong className="block">{found.objective}</strong><span className="text-bark">{statuses[found.status]}{agent.paused && found.status === 'active' ? `, but ${agent.name} is paused` : ''}</span></span>
        <Icon name="forward" size={20} className="shrink-0" /><span className="sr-only">Open this search</span>
      </Link>
    )
  }
  const incomplete = needsReview(found)
  const full = isApiError(start.error) && start.error.status === 402
  const limit = { message: errorMessage(start.error), limit: isApiError(start.error) ? start.error.allowance?.limit : undefined }
  return (
    <DraftSummary draft={found} category={category?.label}>
      <div className="mt-4 space-y-3">
        <ApproachSummary value={found} />
        {incomplete && <p>Finish or remove incomplete match questions before starting.</p>}
        <Link className="link inline-flex min-h-11 items-center font-bold" href={`/intentions/${id}`}>Edit matching criteria</Link>
        {start.error && !full && <SaveProblem message={errorMessage(start.error)} />}
        <div className="flex flex-wrap gap-2.5">
          <Button disabled={incomplete} busy={start.isPending} busyLabel="Starting" onClick={() => start.mutate()}>Start looking</Button>
          <ButtonLink variant="secondary" href={`/intentions/${id}/edit`}>Change details</ButtonLink>
        </div>
        <p className="text-[0.9375rem] text-bark">Nothing has started. If you leave it, it stays a draft under Intentions.</p>
      </div>
      {full && <CapacityReached id={id} action="activate" agent={{ name: agent.name, avatar: agent.avatar_id, accent: agent.accent, autonomy: agent.autonomy, paused: agent.paused }} {...limit} onClose={() => start.reset()} />}
    </DraftSummary>
  )
}

function MemoryCard({ id, agent, onMemory }: { id: string; agent: Agent; onMemory: (id: string) => void }) {
  const memories = useMemories()
  const { remove } = useMemoryActions()
  const [forgotten, setForgotten] = useState(false)
  if (!memories.data) return memories.isError ? null : <Skeleton className="h-20" />
  const memory = memories.data.items.find((item) => item.id === id)
  if (!memory || forgotten) return <p className={box}>{agent.name} no longer remembers this.</p>
  const level = levelOf(visibilityOf(memory))
  return (
    <div className={box}>
      <p className="text-[0.9375rem] text-bark">{agent.name} remembers</p>
      <p className="mt-0.5 font-bold">{memory.body}</p>
      <p className="mt-1.5 text-[0.9375rem]"><strong>{level.label}.</strong> {level.means}</p>
      <div className="mt-3 flex flex-wrap gap-2.5">
        <Button variant="secondary" onClick={() => onMemory(id)}>Correct it or change who hears it</Button>
        <ConfirmAction
          trigger={(open) => <Button variant="quiet" onClick={open}>Forget this</Button>}
          title="Forget this?" danger
          consequence={`${agent.name} deletes “${memory.body}” and stops using it. Your message stays in this conversation until you clear it.`}
          confirmLabel="Forget it" cancelLabel="Keep it"
          onConfirm={async () => { await remove.mutateAsync(id); setForgotten(true) }}
        />
      </div>
    </div>
  )
}
