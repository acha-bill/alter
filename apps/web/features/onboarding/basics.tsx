'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, TextArea, TextField } from '@/components'
import { CityPicker } from './city'
import { SaveProblem } from '@/features/agent/look-panels'
import type { Draft } from './intention'
import { useDraft } from '@/features/agent/draft'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { useFlow, useKeepMe } from './flow'
import { Frame } from './frame'

export const openings = [
  ['Make friends', 'Find a friend to explore local cafés and go for a walk on Saturday mornings', 'friendship'],
  ['Find a relationship', 'Find someone interested in a serious relationship', 'dating'],
  ['Learn together', 'Find someone to practise Spanish with online after work', 'learning'],
  ['Build something', 'Meet a co-founder who wants to build an app for independent artists', 'entrepreneurship'],
  ['Find a mentor', 'Find a product design mentor who can give me feedback on my portfolio', 'mentorship'],
] as const

export function Welcome() {
  const { me, go } = useFlow()
  const [goal, write] = useDraft<Draft>(`${me.id}.intention`)
  const text = goal?.text ?? ''
  const change = (value: string) => write(value ? { part: 'describe', text: value, category: openings.find(([, idea]) => idea === value)?.[2] } : null)
  return (
    <Frame title="Who would you like to meet?" stageHeight="high" inlineFooter
      footer={<Button size="lg" block onClick={() => { if (!text.trim()) change(''); go('you') }}>
        {text.trim() ? 'Continue with this idea' : 'Decide later'}
      </Button>}
    >
      <TextArea label="Tell me in your own words" rows={2} maxLength={1000} value={text}
        placeholder="I’d love to meet someone for a Saturday walk and coffee." onChange={(event) => change(event.target.value)} />
      <p className="mt-3 mb-2 text-sm font-bold text-bark">Need an idea?</p>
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
  const [draft, setDraft] = useDraft<{ name: string; place?: string }>(`${me.id}.you`)
  const [tried, setTried] = useState(false)
  const [goal, write] = useDraft<Draft>(`${me.id}.intention`)
  const confirmed = me.onboarding_step !== 'eligibility'
  const name = draft?.name ?? me.first_name
  const place = draft?.place ?? me.area_label
  const save = useMutation({
    mutationFn: async () => {
      const firstName = name.trim()
      const named = confirmed ? me : await call(api.POST('/v1/me/eligibility', { body: { first_name: firstName } }))
      if (named.first_name === firstName && place === named.area_label) return named
      return call(api.PATCH('/v1/me', { body: {
        ...(named.first_name !== firstName && { first_name: firstName }),
        ...(named.area_label !== place && { area_label: place }),
      } }))
    },
    onSuccess: async (next) => {
      if (goal?.part === 'describe' && goal.text.trim() && !goal.id) {
        // A failed interpretation leaves the original sentence editable at review.
        const plan = await call(api.POST('/v1/intentions/parse', { body: { text: goal.text.trim(), ...(goal.category && { draft: { category: goal.category } }) } })).catch(() => null)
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
          <Button type="submit" size="lg" block busy={save.isPending} busyLabel="One moment">Continue</Button>
        </div>}>
        <TextField label="First name" value={name} maxLength={40} autoComplete="given-name"
          error={tried && !name.trim() ? 'Write your first name.' : undefined} onChange={event => setDraft({ name: event.target.value, place })} />
        <div className="mt-5 space-y-2">
          <CityPicker value={place} onChange={place => setDraft({ name, place })} />
          <p className="text-sm text-bark">I’ll share your place when I introduce you. You can hide it in Settings.</p>
        </div>
      </Frame>
    </form>
  )
}

export function Place() {
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const [area, setArea] = useState(me.area_label)
  const save = useMutation({
    mutationFn: () => call(api.PATCH('/v1/me', { body: { area_label: area } })),
    onSuccess: (next) => {
      keep(next)
      go(me.onboarding_step === 'intention' ? 'intention' : me.onboarding_step === 'personality' ? 'check' : 'about')
    },
  })
  return (
    <Frame title="Where should I look?"
      intro="Choose a city for nearby introductions. A province or country works for an online search."
      footer={<div>
        <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
        <Button block size="lg" busy={save.isPending} busyLabel="Saving" onClick={() => save.mutate()}>
          {area ? 'Save and continue' : 'Continue without a place'}
        </Button>
      </div>}>
      <CityPicker value={area} onChange={setArea} />
    </Frame>
  )
}
