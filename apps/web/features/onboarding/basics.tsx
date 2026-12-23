'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ChoiceGroup, TextArea, TextField } from '@/components'
import { CityPicker } from './city'
import { SaveProblem } from '@/features/agent/look-panels'
import type { Draft } from './intention'
import { useDraft } from '@/features/agent/draft'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { Chips } from './chips'
import { useFlow, useKeepMe } from './flow'
import { Frame } from './frame'
import { browserZone, clockIn, languageNames, LANGUAGES, matchZones, zoneName } from './places'

const openings = [
  ['Make friends', 'Meet a new friend for a weekend walk'],
  ['Learn together', 'Find someone to practise Spanish with online'],
  ['Build something', 'Meet a co-founder for a new project'],
  ['Find a mentor', 'Find a mentor in product design'],
] as const

export function Welcome() {
  const { me, go } = useFlow()
  const [goal, write] = useDraft<Draft>(`${me.id}.intention`)
  const text = goal?.text ?? ''
  const change = (value: string) => write(value ? { part: 'describe', text: value } : null)
  return (
    <Frame title="Who would you like to meet?" stageHeight="high"
      footer={<Button size="lg" block next="Next, tell me your name. Nothing starts without your say." onClick={() => { if (!text.trim()) change(''); go('you') }}>
        {text.trim() ? 'Continue with this idea' : 'Decide later'}
      </Button>}
    >
      <TextArea label="Tell me in your own words" rows={3} maxLength={1000} value={text}
        placeholder="I’d love to meet someone who…" onChange={(event) => change(event.target.value)} />
      <p className="mt-5 mb-3 text-sm font-bold text-bark">Or try an idea and make it yours</p>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,8rem),1fr))] gap-2.5">
        {openings.map(([label, idea]) => (
          <button key={label} type="button" aria-pressed={text === idea}
            className="min-h-12 rounded-full bg-paper px-2 py-2 text-[1rem] font-bold shadow-clay ring-1 ring-ink/15 hover:bg-moss-100 aria-pressed:bg-moss-700 aria-pressed:text-paper"
            onClick={() => change(idea)}>{label}</button>
        ))}
      </div>
    </Frame>
  )
}

export function You() {
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const [draft, setDraft] = useDraft<{ name: string }>(`${me.id}.you`)
  const [tried, setTried] = useState(false)
  const [goal, write] = useDraft<Draft>(`${me.id}.intention`)
  const confirmed = me.onboarding_step !== 'eligibility'
  const name = draft?.name ?? me.first_name
  const save = useMutation({
    mutationFn: async () => {
      if (confirmed) return name.trim() === me.first_name ? me : call(api.PATCH('/v1/me', { body: { first_name: name.trim() } }))
      await call(api.PATCH('/v1/me', { body: { timezone: browserZone() } }))
      return call(api.POST('/v1/me/eligibility', { body: { first_name: name.trim() } }))
    },
    onSuccess: async (next) => {
      if (goal?.part === 'describe' && goal.text.trim() && !goal.id) {
        // A failed interpretation leaves the original sentence editable at review.
        const plan = await call(api.POST('/v1/intentions/parse', { body: { text: goal.text.trim() } })).catch(() => null)
        if (plan) write({ ...goal, ...plan, part: 'review' })
      }
      setDraft(null)
      keep(next)
      go('check')
    },
  })

  return (
    <form noValidate onSubmit={event => {
      event.preventDefault()
      setTried(true)
      if (name.trim()) save.mutate()
    }}>
      <Frame title="What should I call you?"
        footer={<div className="space-y-3">
          <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
          <Button type="submit" size="lg" block busy={save.isPending} busyLabel="One moment">{goal?.text ? 'Show me what you heard' : 'Continue'}</Button>
        </div>}>
        <TextField label="First name" hint="People I introduce you to will see this name." value={name} maxLength={40} autoComplete="given-name"
          error={tried && !name.trim() ? 'Write your first name.' : undefined} onChange={event => setDraft({ name: event.target.value })} />
      </Frame>
    </form>
  )
}

type PlaceDraft = { area: string; zone: string; languages: string[] }

export function Place() {
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const [draft, setDraft] = useDraft<PlaceDraft>(`${me.id}.city`)
  const now: PlaceDraft = draft ?? {
    area: me.area_label,
    zone: me.timezone && me.timezone !== 'UTC' ? me.timezone : browserZone(),
    languages: languageNames(me.languages),
  }
  const save = useMutation({
    mutationFn: (area: string) =>
      call(api.PATCH('/v1/me', { body: { area_label: area, timezone: now.zone, languages: now.languages } })),
    onSuccess: (next) => {
      setDraft(null)
      keep(next)
      go(me.onboarding_step === 'personality' ? 'check' : me.onboarding_step === 'intention' ? 'intention' : 'about')
    },
  })
  const area = now.area.trim()
  return (
    <form noValidate onSubmit={(event) => { event.preventDefault(); save.mutate(area) }}>
      <Frame
        title="Where should I look?"
        intro="Choose a city for nearby introductions. You can also share just your province or country."
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Saving" next={area ? 'I’ll save the place you chose.' : 'You can add a place later.'}>
              {area ? 'Save and continue' : 'Continue without a place'}
            </Button>
          </div>
        }
      >
        <div className="space-y-9">
          <CityPicker value={now.area} onChange={area => setDraft({ ...now, area })} />
          <Zone value={now.zone} onChange={(zone) => setDraft({ ...now, zone })} />
          <Chips
            legend="Languages you speak"
            hint="Your agent looks for people you can talk to."
            suggestions={LANGUAGES}
            value={now.languages}
            onChange={(languages) => setDraft({ ...now, languages })}
            max={10}
            addLabel="Another language"
          />
        </div>
      </Frame>
    </form>
  )
}

/** Asks for the browser's permission only after saying what for. */
function Zone({ value, onChange }: { value: string; onChange: (zone: string) => void }) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const found = matchZones(query)
  return (
    <div>
      <p className="font-bold">Time zone</p>
      <p className="mt-1">{zoneName(value)}. It is {clockIn(value)} there now.</p>
      {open ? (
        <div className="mt-4 space-y-4">
          <TextField label="Find your time zone" hint="Type a large city in it, such as Lagos or Toronto." optional value={query} autoComplete="off" onChange={(event) => setQuery(event.target.value)} />
          {query.trim().length > 1 && (found.length
            ? <ChoiceGroup legend="Tap yours" layout="wrap" value={value} onChange={(zone) => { onChange(zone); setOpen(false); setQuery('') }} options={found.map((zone) => ({ value: zone, label: zoneName(zone) }))} />
            : <p role="status" className="text-bark">No time zone has that name. Try the biggest city near you.</p>)}
        </div>
      ) : (
        <Button variant="secondary" className="mt-3" onClick={() => setOpen(true)}>Choose a different time zone</Button>
      )}
    </div>
  )
}
