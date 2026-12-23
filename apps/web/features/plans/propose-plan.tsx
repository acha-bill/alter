'use client'

import { useRef, useState } from 'react'
import { Banner, Button, ChoiceGroup, DateField, FieldError, Sheet, TextField } from '@/components'
import { errorMessage } from '@/lib/api/errors'
import { useNow } from './use-now'
import { useProposePlan } from './use-plans'
import { deviceZone, isoDay, momentOf, nextDays, timeLabel, whenLabel, zoneCity } from './when'

export type PlanDraft = { title?: string; startsAt?: string | null }

const ideas = ['Coffee', 'A walk', 'Lunch', 'A game', 'A video call']
const places = [
  { value: 'cafe', label: 'A café' },
  { value: 'park', label: 'A park' },
  { value: 'library', label: 'A library' },
  { value: 'sports', label: 'A sports centre' },
  { value: 'online', label: 'Online' },
  { value: 'other', label: 'Somewhere else public' },
  { value: 'later', label: 'Decide together later' },
] as const
export type Place = (typeof places)[number]['value']

const parts = [
  { value: 'morning', label: 'Morning', times: ['08:00', '09:00', '10:00', '11:00'] },
  { value: 'afternoon', label: 'Afternoon', times: ['12:00', '13:00', '14:00', '15:00', '16:00', '17:00'] },
  { value: 'evening', label: 'Evening', times: ['18:00', '19:00', '20:00', '21:00'] },
]
const DAYS = 10

/** What the other person reads. The kind of place stays in front, so "Blue Door" is still clear. */
export function placeText(place: Place | null, detail: string): string {
  const named = detail.trim()
  if (!place || place === 'later') return ''
  if (place === 'other') return named
  const kind = places.find(({ value }) => value === place)!.label
  return named ? `${kind}: ${named}` : kind
}

type Props = { conversationId: string; to: string; draft?: PlanDraft; open: boolean; onClose: () => void; onSent?: () => void }

/** Suggest what, when and where. Nothing is sent until the last button. */
export function ProposePlan({ open, ...props }: Props) {
  return open ? <Form {...props} /> : null
}

function Form({ conversationId, to, draft, onClose, onSent }: Omit<Props, 'open'>) {
  const now = useNow()
  const propose = useProposePlan(conversationId)
  const preset = draft?.startsAt ? new Date(draft.startsAt) : null
  const presetTime = preset ? `${String(preset.getHours()).padStart(2, '0')}:${String(preset.getMinutes()).padStart(2, '0')}` : null
  const [title, setTitle] = useState(draft?.title?.slice(0, 100) ?? '')
  const [day, setDay] = useState<string | null>(preset ? isoDay(preset) : null)
  const [otherDay, setOtherDay] = useState(() => Boolean(preset && !nextDays(now, DAYS).some((date) => isoDay(date) === isoDay(preset))))
  const [time, setTime] = useState<string | null>(presetTime)
  const [place, setPlace] = useState<Place | null>(null)
  const [detail, setDetail] = useState('')
  const [checked, setChecked] = useState(false)
  const body = useRef<HTMLDivElement>(null)

  const at = day && time ? momentOf(day, time) : null
  const past = Boolean(at && at <= now)
  const where = placeText(place, detail)
  const problems = {
    title: title.trim() ? undefined : 'Say what you would like to do.',
    day: day ? undefined : 'Choose a day.',
    time: !time ? 'Choose a time.' : past ? 'That time has already passed. Choose a later one.' : undefined,
    place: place ? undefined : 'Choose where, or decide together later.',
    detail: place === 'other' && !detail.trim() ? 'Say which place you mean.' : undefined,
  }
  const show: Partial<typeof problems> = checked ? problems : past ? { time: problems.time } : {}

  function send() {
    setChecked(true)
    const first = (Object.keys(problems) as (keyof typeof problems)[]).find((key) => problems[key])
    if (first || !at) {
      const section = body.current?.querySelector(`[data-part="${first === 'detail' ? 'place' : first}"]`)
      section?.scrollIntoView({ block: 'start' })
      section?.querySelector<HTMLElement>(first === 'detail' ? 'input[type=text]' : 'input')?.focus({ preventScroll: true })
      return
    }
    propose.mutate({ title: title.trim(), place: where, starts_at: at.toISOString() }, { onSuccess: () => { onSent?.(); onClose() } })
  }

  return (
    <Sheet
      open
      onClose={() => !propose.isPending && onClose()}
      title="Suggest a plan"
      footer={
        <>
          {at && !past && title.trim() && <p className="mb-3 text-center leading-snug"><strong>{title.trim()}</strong>, {whenLabel(at, now)}{where && `. ${where}`}</p>}
          {propose.isError && <Banner tone="problem" className="mb-3">{errorMessage(propose.error)}</Banner>}
          <Button block busy={propose.isPending} busyLabel="Sending" next="They can answer yes, maybe or no. Nothing is booked or paid for." onClick={send}>Send this plan to {to}</Button>
        </>
      }
    >
      <div ref={body} className="space-y-8">
        <div data-part="title">
          <TextField label="What would you like to do?" maxLength={100} value={title} onChange={(event) => setTitle(event.target.value)} error={show.title} />
          <div role="group" aria-label="Fill in a common plan" className="mt-3 flex flex-wrap gap-2">
            {ideas.map((idea) => (
              <button key={idea} type="button" onClick={() => setTitle(idea)} className="min-h-11 rounded-full bg-oat px-4 font-bold transition-colors hover:bg-sand">{idea}</button>
            ))}
          </div>
        </div>

        <div data-part="day">
          <ChoiceGroup
            layout="wrap"
            legend="Which day?"
            value={otherDay ? 'other' : day}
            onChange={(value) => { setOtherDay(value === 'other'); setDay(value === 'other' ? null : value) }}
            options={[...nextDays(now, DAYS).map((date, i) => ({ value: isoDay(date), label: i === 0 ? 'Today' : i === 1 ? 'Tomorrow' : shortDay(date) })), { value: 'other', label: 'Another day' }]}
            error={!otherDay && show.day}
          />
          {otherDay && <DateField className="mt-4" label="The date" hint="Up to a year from now." value={day} onChange={setDay} error={show.day} />}
        </div>

        <div data-part="time" role="group" aria-label="What time?">
          <p className="font-bold">What time?</p>
          <p className="mt-1 mb-3 text-[0.9375rem] leading-snug text-bark">In your time zone, {zoneCity(deviceZone())}. {to === 'the group' ? 'Everyone else sees it in theirs.' : `${to} sees it in theirs.`}</p>
          <div className="space-y-4">
            {presetTime && !parts.some((part) => part.times.includes(presetTime)) && <Times legend="Your agent’s idea" times={[presetTime]} value={time} onChange={setTime} />}
            {parts.map((part) => <Times key={part.value} legend={part.label} times={part.times} value={time} onChange={setTime} />)}
          </div>
          <FieldError>{show.time}</FieldError>
        </div>

        <div data-part="place">
          <ChoiceGroup layout="wrap" legend="Where?" hint="Meet somewhere public with other people around. Leave home addresses out." value={place} onChange={setPlace} options={places} error={show.place} />
          {place && place !== 'later' && (
            <TextField
              className="mt-4"
              label={place === 'online' ? 'How will you call?' : 'Which one?'}
              hint={place === 'online' ? 'For example, the app you would both use.' : 'Its name, or the part of town.'}
              optional={place !== 'other'}
              maxLength={150}
              value={detail}
              onChange={(event) => setDetail(event.target.value)}
              error={show.detail}
            />
          )}
        </div>
      </div>
    </Sheet>
  )
}

const shortDay = (date: Date) => new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short' }).format(date).replace(',', '')

function Times({ legend, times, value, onChange }: { legend: string; times: string[]; value: string | null; onChange: (time: string) => void }) {
  return <ChoiceGroup layout="wrap" legend={legend} value={value} onChange={onChange} options={times.map((time) => ({ value: time, label: timeLabel(momentOf('2026-06-15', time)!) }))} />
}
