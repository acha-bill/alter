'use client'

import { useMutation } from '@tanstack/react-query'
import Link from 'next/link'
import { useState } from 'react'
import { Button, ChoiceGroup, Icon, TextArea } from '@/components'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { Problem } from '@/features/intentions/parts'
import { reasons, type Reason } from './words'

/** What did not fit. Stays between the member and their agent. */
export function Feedback({ id, name, open: startOpen }: { id: string; name: string; open: boolean }) {
  const [open, setOpen] = useState(startOpen)
  const [chosen, setChosen] = useState<Reason[]>([])
  const [note, setNote] = useState('')
  const send = useMutation({
    mutationFn: () => call(api.POST('/v1/discoveries/{id}/feedback', { params: { path: { id } }, body: { reasons: chosen, ...(note.trim() && { note: note.trim() }) } })),
  })
  if (send.isSuccess) {
    return (
      <p role="status" className="flex gap-3 rounded-lg bg-moss-100 px-4.5 py-4 text-moss-800">
        <Icon name="check" size={22} className="mt-0.5 shrink-0" />
        <span>I’ve saved your feedback privately for my next search. In Settings, open <Link className="link" href="/settings/sharing">What I share</Link> and choose “Edit or remove saved details” to change it.</span>
      </p>
    )
  }
  if (!open) return <Button variant="secondary" onClick={() => setOpen(true)} next={`Private to you and your agent. ${name} never sees it.`}>Tell me what did not fit</Button>
  return (
    <form
      noValidate
      className="space-y-6 rounded-xl bg-paper p-5 shadow-clay ring-1 ring-ink/8 sm:p-6"
      onSubmit={(event) => {
        event.preventDefault()
        if (chosen.length && !send.isPending) send.mutate()
      }}
    >
      <ChoiceGroup multiple layout="wrap" legend="What did not fit?" hint={`Tap all that apply. I search differently because of it. ${name} never sees it.`} options={reasons} value={chosen} onChange={setChosen} />
      <TextArea label="Anything to add?" optional rows={2} maxLength={300} value={note} onChange={(event) => setNote(event.target.value)} />
      {send.isError && <Problem>{errorMessage(send.error)}</Problem>}
      <Button type="submit" variant="secondary" busy={send.isPending} busyLabel="Saving" disabled={!chosen.length} next={chosen.length ? 'Only you and your agent can see this feedback. You can delete it in Settings.' : 'Choose at least one first.'}>Save this for next time</Button>
    </form>
  )
}
