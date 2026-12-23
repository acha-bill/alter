'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, DateField, FieldError, Sheet, TextField, useToast } from '@/components'
import { useNow } from '@/features/plans/use-now'
import { capital, deviceZone, longDay, momentOf, timeLabel, whenLabel, zoneCity } from '@/features/plans/when'
import { usePreferences } from '@/features/settings/use-settings'
import { errorMessage } from '@/lib/api/errors'
import { CancelReminder } from './cancel-reminder'
import { arrival, BODY_MAX, dayFor, dueAt, type When } from './reminder'
import { useAddReminder, useReminders } from './use-reminders'

const times = [['09:00', 'Morning'], ['14:00', 'Afternoon'], ['19:00', 'Evening']] as const

/** What is already set about one person, and the way to add another. */
export function PersonReminders({ connectionId, name, onAdd }: { connectionId: string; name: string; onAdd: () => void }) {
  const reminders = useReminders()
  const now = useNow()
  const mine = reminders.data?.filter((item) => item.connection_id === connectionId) ?? []
  return (
    <>
      {mine.length > 0 ? (
        <ul className="mb-3 space-y-3">
          {mine.map((item) => (
            <li key={item.id} className="rounded-lg bg-paper p-3.5 leading-snug ring-1 ring-ink/10">
              <p className="font-bold [overflow-wrap:anywhere]">{item.body}</p>
              <p className="text-[0.9375rem] text-bark">{capital(whenLabel(new Date(item.due_at), now))}</p>
              <CancelReminder reminder={item} trigger={(open) => <button type="button" onClick={open} className="link min-h-11 text-[0.9375rem] font-bold">Cancel reminder<span className="sr-only">: {item.body}</span></button>} />
            </li>
          ))}
        </ul>
      ) : <p className="mb-3 text-bark">Your agent can remind you about {name} on a day you choose. {name} is not told.</p>}
      {reminders.isError && <Banner tone="problem" className="mb-3">Your reminders did not load. {errorMessage(reminders.error)}</Banner>}
      <Button block variant="secondary" onClick={onAdd}>Remind me</Button>
      <Link href="/notifications/reminders" className="link mt-1 inline-flex min-h-11 items-center font-bold">See all your reminders</Link>
    </>
  )
}

type Props = { connectionId: string; name: string; open: boolean; onClose: () => void }

/** Nothing is set until the last button, which says the exact day and time. */
export function RemindMe({ open, ...props }: Props) {
  return open ? <Form {...props} /> : null
}

function Form({ connectionId, name, onClose }: Omit<Props, 'open'>) {
  const now = useNow()
  const add = useAddReminder()
  const toast = useToast()
  const preferences = usePreferences()
  const [body, setBody] = useState(`Write to ${name}`)
  const [when, setWhen] = useState<When | null>(null)
  const [picked, setPicked] = useState<string | null>(null)
  const [time, setTime] = useState<string>('09:00')
  const [checked, setChecked] = useState(false)
  const due = dueAt(when, picked, time, now)
  const at = 'at' in due ? due.at : null
  const problem = checked && 'problem' in due ? due.problem : undefined
  const day = (value: Exclude<When, 'pick'>) => longDay(dayFor(value, now), now)

  function save() {
    setChecked(true)
    if (!body.trim() || !at) return
    add.mutate({ connection_id: connectionId, body: body.trim(), due_at: at.toISOString() }, {
      onSuccess: () => { toast({ message: `Reminder set for ${whenLabel(at, now)}.` }); onClose() },
    })
  }

  return (
    <Sheet
      open
      onClose={() => !add.isPending && onClose()}
      title={`Remind me about ${name}`}
      footer={
        <>
          {at && <p className="mb-3 text-center leading-snug font-bold">{capital(whenLabel(at, now))}</p>}
          {add.isError && <Banner tone="problem" className="mb-3">{errorMessage(add.error)}</Banner>}
          <Button block busy={add.isPending} busyLabel="Setting" next={`Only you see it. ${name} is not told.`} onClick={save}>Set reminder</Button>
        </>
      }
    >
      <div className="space-y-8">
        <TextField label="What should the reminder say?" maxLength={BODY_MAX} value={body} onChange={(event) => setBody(event.target.value)} error={checked && !body.trim() ? 'Write what to remind you about.' : undefined} />
        <div>
          <ChoiceGroup<When>
            legend="When?"
            value={when}
            onChange={setWhen}
            error={when ? undefined : problem}
            options={[
              { value: 'tomorrow', label: 'Tomorrow', description: day('tomorrow') },
              { value: 'week', label: 'In a week', description: day('week') },
              { value: 'month', label: 'In a month', description: day('month') },
              { value: 'pick', label: 'Pick a day', description: 'Any day in the next two years' },
            ]}
          />
          {when === 'pick' && <DateField className="mt-4" label="The date" value={picked} onChange={setPicked} />}
          {when && <FieldError>{problem}</FieldError>}
        </div>
        <ChoiceGroup
          layout="wrap"
          legend="At what time?"
          hint={`In your time zone, ${zoneCity(deviceZone())}.`}
          value={time}
          onChange={setTime}
          options={times.map(([value, label]) => ({ value, label: `${label}, ${timeLabel(momentOf('2026-06-15', value)!)}` }))}
        />
        <p className="leading-snug"><strong>How it arrives.</strong> {arrival(preferences.data)}</p>
      </div>
    </Sheet>
  )
}
