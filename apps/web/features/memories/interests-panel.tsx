'use client'

import { Button, ErrorState, Icon, Loading, Skeleton } from '@/components'
import { levelOf, visibilityOf, type Memory } from './copy'
import { useMemories } from './data'

export function interestsOf(items: readonly Memory[]) {
  return items.filter(({ category }) => category === 'interests')
}

type Props = {
  agentName: string
  onAdd: () => void
  onEdit: (id: string) => void
}

export function InterestsPanel({ agentName, onAdd, onEdit }: Props) {
  const interests = useMemories()
  if (interests.isError && !interests.data) return <ErrorState title="Interests did not load" error={interests.error} onRetry={() => void interests.refetch()} />
  if (!interests.data) return <Loading label="Loading interests" className="mx-auto max-w-2xl space-y-3 px-5 sm:px-8"><Skeleton className="h-14" /><Skeleton className="h-24" /></Loading>

  const items = interestsOf(interests.data.items)
  return (
    <section className="mx-auto max-w-2xl px-5 pb-10 sm:px-8">
      <h2 className="display text-[1.625rem]">Your interests</h2>
      <p className="mt-2 text-bark">Tell {agentName} what you enjoy in Talk. You decide which interests help find a match and which ones {agentName} can mention to other agents.</p>
      <Button icon="chats" className="mt-4" onClick={onAdd}>Add an interest in Talk</Button>
      {items.length ? (
        <ul className="mt-5 divide-y divide-dashed divide-ink/20">
          {items.map((item) => {
            const level = levelOf(visibilityOf(item))
            return (
              <li key={item.id}>
                <button type="button" onClick={() => onEdit(item.id)} className="flex w-full items-center gap-3 rounded-md py-4 text-left leading-snug">
                  <span className="min-w-0 flex-1">
                    <span className="block font-bold [overflow-wrap:anywhere]">{item.body}</span>
                    <span className="mt-1.5 flex items-center gap-1.5 text-[0.9375rem] text-bark">
                      <Icon name={level.value === 'shareable' ? 'eye' : 'lock'} size={16} className="shrink-0" />
                      {level.label}
                      {(item.certainty === 'inferred' || item.needs_review) && ' · Please confirm'}
                    </span>
                  </span>
                  <span className="link shrink-0 font-bold">Edit</span>
                </button>
              </li>
            )
          })}
        </ul>
      ) : (
        <p className="mt-6 rounded-lg bg-paper p-5 leading-snug text-bark">No interests yet. Try telling {agentName} something like “I enjoy hiking on weekends.”</p>
      )}
    </section>
  )
}
