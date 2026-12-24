'use client'

import { useState } from 'react'
import { Button, ChoiceGroup, ConfirmAction, Sheet, TextArea } from '@/components'
import { SaveProblem } from '@/features/agent/look-panels'
import { errorMessage } from '@/lib/api/errors'
import { kindOf, levelOf, LEVELS, RESTRICTED, visibilityOf, type Memory } from './copy'
import { useMemoryActions } from './data'
import { HeardExample } from './heard'

const levels = [...LEVELS, RESTRICTED].map(({ value, label, means }) => ({ value, label, description: means }))

export function MemorySheet({ memory, agentName, you, onClose }: { memory: Memory; agentName: string; you: string; onClose: () => void }) {
  const { change, remove } = useMemoryActions()
  const [body, setBody] = useState(memory.body)
  const [visibility, setVisibility] = useState(visibilityOf(memory))
  const words = body.trim()
  const interest = memory.category === 'interests'
  const confirm = memory.certainty === 'inferred' || memory.needs_review
  const changed = confirm || words !== memory.body || visibility !== visibilityOf(memory)

  function save() {
    if (!words || !changed) return
    change.mutate({
      id: memory.id,
      ...(words !== memory.body && { body: words }),
      ...(visibility !== visibilityOf(memory) && { visibility }),
      ...(confirm && { confirm: true }),
    }, { onSuccess: onClose })
  }

  return (
    <Sheet
      open onClose={onClose} title={interest ? 'Edit interest' : 'Edit detail'}
      footer={
        <div className="space-y-3">
          <SaveProblem message={change.error ? errorMessage(change.error) : undefined} />
          <div className="flex flex-wrap gap-2.5">
            <Button busy={change.isPending} busyLabel="Saving" disabled={!words || !changed} onClick={save}>{confirm ? 'Confirm and save' : 'Save changes'}</Button>
            <ConfirmAction
              trigger={(open) => <Button variant="quiet" disabled={change.isPending} onClick={open}>Forget this</Button>}
              title="Forget this?" danger consequence={`${agentName} deletes “${memory.body}” and stops using it. This cannot be undone.`}
              confirmLabel="Forget it" cancelLabel="Keep it"
              onConfirm={async () => { await remove.mutateAsync(memory.id); onClose() }}
            />
          </div>
        </div>
      }
    >
      <div className="space-y-7">
        <p className="text-bark">{memory.source_text}</p>
        <TextArea label={interest ? 'Interest' : 'Saved detail'} rows={3} maxLength={500} value={body} error={!words ? 'Enter a description or choose Forget this.' : undefined} onChange={(event) => setBody(event.target.value)} />
        <ChoiceGroup legend="Who may hear it?" value={visibility} onChange={setVisibility} options={levels} />
        <HeardExample asks={kindOf(memory.category).asks} fact={words || 'Your words'} level={levelOf(visibility)} you={you} />
      </div>
    </Sheet>
  )
}
