'use client'

import { useState } from 'react'
import { Button, ConfirmAction, EmptyState, ErrorState, Icon, Loading, Skeleton, TextField } from '@/components'
import type { Agent } from '@/features/agent/data'
import { SaveProblem } from '@/features/agent/look-panels'
import { errorMessage } from '@/lib/api/errors'
import { useMe } from '@/lib/me'
import { KINDS, kindOf, levelOf, visibilityOf, type Memory } from './copy'
import { useMemories, useMemoryActions } from './data'
import { HearingSheet } from './hearing-sheet'
import { MemorySheet } from './memory-sheet'

/** Every word has to appear somewhere in the memory, its group or its privacy level. */
export function search(memories: Memory[], text: string): Memory[] {
  const plain = (value: string) => value.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase()
  const words = plain(text).split(/\s+/).filter(Boolean)
  return memories.filter((memory) => {
    const all = plain(`${memory.body} ${kindOf(memory.category).label} ${levelOf(visibilityOf(memory)).label}`)
    return words.every((word) => all.includes(word))
  })
}

/** Unconfirmed memories shown before asking for the rest. */
const FEW = 3
const uncertain = ({ certainty, needs_review }: Memory) => certainty === 'inferred' || needs_review

/** `opened` is a memory to open straight away, when the member came from the conversation. */
export function MemoriesPanel({ agent, opened, onOpened }: { agent: Agent; opened?: string; onOpened: () => void }) {
  const memories = useMemories()
  const { data: me } = useMe()
  const [text, setText] = useState('')
  const [every, setEvery] = useState(false)
  const [sheet, setSheet] = useState<'new' | 'hearing' | string>()
  if (memories.isError && !memories.data) return <ErrorState title="Memories did not load" error={memories.error} onRetry={() => void memories.refetch()} />
  if (!memories.data) return <Loading label="Loading memories" className="mx-auto max-w-2xl space-y-3 px-5 sm:px-8"><Skeleton className="h-14" /><Skeleton className="h-24" /><Skeleton className="h-24" /></Loading>

  const all = memories.data.items
  const check = all.filter(uncertain)
  const shown = every ? check : check.slice(0, FEW)
  const found = search(all.filter((memory) => !uncertain(memory)), text)
  const groups = KINDS.map((kind) => ({ ...kind, items: found.filter(({ category }) => category === kind.id) })).filter(({ items }) => items.length)
  const open = sheet ?? opened
  const editing = all.find(({ id }) => id === open)
  const close = () => { setSheet(undefined); onOpened() }
  return (
    <div className="mx-auto max-w-2xl px-5 pb-10 sm:px-8">
      <p className="text-bark">Everything {agent.name} has written down about you. You decide what stays, and who may hear it.</p>
      <div className="mt-4 flex flex-wrap gap-2.5">
        <Button icon="plus" onClick={() => setSheet('new')}>Add a memory</Button>
        <Button variant="secondary" icon="eye" onClick={() => setSheet('hearing')}>See what other agents can hear</Button>
      </div>
      {check.length > 0 && (
        <section className="mt-9">
          <h2 className="display text-[1.625rem]">Is this right?</h2>
          <p className="mt-1 mb-4 text-bark">{agent.name} worked these out, or they may be out of date.</p>
          <ul className="space-y-3">{shown.map((memory) => <Unsure key={memory.id} memory={memory} agent={agent} onCorrect={() => setSheet(memory.id)} />)}</ul>
          {check.length > shown.length && <Button variant="secondary" className="mt-4" onClick={() => setEvery(true)}>Show {check.length - shown.length} more to check</Button>}
        </section>
      )}
      {all.length > check.length && <TextField className="mt-9" label="Search memories" type="search" optional value={text} onChange={(event) => setText(event.target.value)} />}
      {!all.length && <EmptyState title="Nothing written down yet">Add a memory here, or tell {agent.name} something in Talk.</EmptyState>}
      <div aria-live="polite">
        {all.length > check.length && !groups.length && <p className="mt-6">No memory matches “{text}”. <button type="button" className="link font-bold" onClick={() => setText('')}>Show all memories</button></p>}
      </div>
      {groups.map(({ id, label, items }) => (
        <section key={id} className="mt-9">
          <h2 className="display text-[1.625rem]">{label}</h2>
          <ul className="mt-2 divide-y divide-dashed divide-ink/20">
            {items.map((memory) => {
              const level = levelOf(visibilityOf(memory))
              return (
                <li key={memory.id}>
                  <button type="button" onClick={() => setSheet(memory.id)} className="group flex w-full items-center gap-4 rounded-md py-3.5 text-left leading-snug">
                    <span className="min-w-0 flex-1">
                      <span className="block font-bold break-words">{memory.body}</span>
                      <span className="mt-0.5 block text-[0.9375rem] text-bark">{memory.source_text}</span>
                      <span className="mt-1.5 inline-flex items-center gap-1.5 rounded-full bg-oat px-3 py-0.5 text-[0.875rem] font-bold"><Icon name={visibilityOf(memory) === 'shareable' ? 'eye' : 'lock'} size={15} />{level.label}</span>
                    </span>
                    <span className="link shrink-0 font-bold">Change</span>
                  </button>
                </li>
              )
            })}
          </ul>
        </section>
      ))}
      {(open === 'new' || editing) && <MemorySheet key={open} memory={editing} agentName={agent.name} you={me?.first_name ?? 'you'} onClose={close} />}
      {open === 'hearing' && <HearingSheet kinds={KINDS.filter(({ id }) => all.some(({ category }) => category === id)).map(({ id }) => id)} agentName={agent.name} onClose={close} />}
    </div>
  )
}

function Unsure({ memory, agent, onCorrect }: { memory: Memory; agent: Agent; onCorrect: () => void }) {
  const { change, remove } = useMemoryActions()
  return (
    <li className="rounded-lg bg-ochre-100 px-5 py-4 leading-snug">
      <p className="font-bold">{memory.body}</p>
      <p className="mt-0.5 text-[0.9375rem]">{memory.source_text}</p>
      <div className="mt-3 flex flex-wrap gap-2.5">
        <Button variant="secondary" busy={change.isPending} busyLabel="Saving" onClick={() => change.mutate({ id: memory.id, confirm: true })}>Yes, that is right</Button>
        <Button variant="secondary" onClick={onCorrect}>Correct it</Button>
        <ConfirmAction
          trigger={(show) => <Button variant="quiet" onClick={show}>Forget it</Button>}
          title="Forget this?" danger consequence={`${agent.name} deletes “${memory.body}” and stops using it. This cannot be undone.`}
          confirmLabel="Forget it" cancelLabel="Keep it" onConfirm={async () => { await remove.mutateAsync(memory.id) }}
        />
      </div>
      {change.error && <SaveProblem className="mt-3" message={errorMessage(change.error)} />}
    </li>
  )
}
