'use client'

import { useState } from 'react'
import { Button, ChoiceGroup, ConfirmAction, Sheet, TextArea } from '@/components'
import { SaveProblem } from '@/features/agent/look-panels'
import { errorMessage } from '@/lib/api/errors'
import { KINDS, kindOf, levelOf, LEVELS, RESTRICTED, visibilityOf, type Memory, type MemoryCategory, type Visibility } from './copy'
import { useMemoryActions } from './data'
import { HeardExample } from './heard'

const levels = [...LEVELS, RESTRICTED].map(({ value, label, means }) => ({ value, label, description: means }))

/** Add something new, or correct what is there. Nothing changes until it is saved. */
export function MemorySheet({ memory, agentName, you, onClose }: { memory?: Memory; agentName: string; you: string; onClose: () => void }) {
  const { add, change, remove } = useMemoryActions()
  const [body, setBody] = useState(memory?.body ?? '')
  const [category, setCategory] = useState<MemoryCategory | null>(memory?.category ?? null)
  const [visibility, setVisibility] = useState<Visibility>(memory ? visibilityOf(memory) : 'private')
  const [tried, setTried] = useState(false)
  const words = body.trim()
  const busy = add.isPending || change.isPending
  const problem = add.error ?? change.error
  const changed = !memory || words !== memory.body || visibility !== visibilityOf(memory)

  async function save() {
    setTried(true)
    if (!words || !category) return
    try {
      if (memory) await change.mutateAsync({ id: memory.id, ...(words !== memory.body && { body: words }), ...(visibility !== visibilityOf(memory) && { visibility }) })
      else await add.mutateAsync({ category, body: words, visibility })
      onClose()
    } catch {
      // Shown above the buttons.
    }
  }

  return (
    <Sheet
      open onClose={onClose} title={memory ? 'Correct this memory' : `Tell ${agentName} something`}
      footer={
        <div className="space-y-3">
          <SaveProblem message={problem ? errorMessage(problem) : undefined} />
          <div className="flex flex-wrap gap-2.5">
            <Button busy={busy} busyLabel="Saving" disabled={!changed} onClick={() => void save()}>{memory ? 'Save changes' : 'Save this memory'}</Button>
            {memory && (
              <ConfirmAction
                trigger={(open) => <Button variant="quiet" onClick={open}>Forget this</Button>}
                title="Forget this?" danger consequence={`${agentName} deletes “${memory.body}” and stops using it. This cannot be undone.`}
                confirmLabel="Forget it" cancelLabel="Keep it"
                onConfirm={async () => { await remove.mutateAsync(memory.id); onClose() }}
              />
            )}
          </div>
        </div>
      }
    >
      <div className="space-y-7">
        {memory && <p className="text-bark">{kindOf(memory.category).label}. {memory.source_text}</p>}
        <TextArea label="What should it know?" rows={3} maxLength={500} value={body} error={tried && !words ? 'Write what it should remember.' : undefined} onChange={(event) => setBody(event.target.value)} />
        {!memory && (
          <ChoiceGroup legend="What is it about?" layout="wrap" error={tried && !category ? 'Tap the one that fits best.' : undefined} value={category} onChange={setCategory} options={KINDS.filter(({ id }) => id !== 'feedback').map(({ id, label }) => ({ value: id, label }))} />
        )}
        <ChoiceGroup legend="Who may hear it?" value={visibility} onChange={setVisibility} options={levels} />
        <HeardExample asks={category ? kindOf(category).asks : 'What can you tell me about your person?'} fact={words || 'Your words'} level={levelOf(visibility)} you={you} />
      </div>
    </Sheet>
  )
}
