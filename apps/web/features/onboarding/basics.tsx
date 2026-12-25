'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, Icon, TextField } from '@/components'
import { CityPicker } from './city'
import { SaveProblem } from '@/features/agent/look-panels'
import { useDraft } from '@/features/agent/draft'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { GuideStage } from './agent-stage'
import { finishStep, useFlow, useKeepMe } from './flow'
import { Frame } from './frame'

const promise = [
  ['chats', 'You say who you’d like to meet.'],
  ['discoveries', 'I talk to other agents and check for a real fit.'],
  ['lock', 'A chat opens only if you both say yes.'],
] as const

export function You() {
  const { me, go, invite } = useFlow()
  const keep = useKeepMe()
  const [draft, setDraft] = useDraft<string>(`${me.id}.first-name`)
  const [tried, setTried] = useState(false)
  const name = draft ?? me.first_name
  const save = useMutation({
    mutationFn: async () => {
      const first_name = name.trim()
      const named = me.onboarding_step === 'eligibility' ? await call(api.POST('/v1/me/eligibility', { body: { first_name } })) : me
      if (named.first_name !== first_name) await call(api.PATCH('/v1/me', { body: { first_name } }))
      // Details about the member come later, once there is a plan they can improve.
      return finishStep('about')
    },
    onSuccess: (next) => {
      setDraft(null)
      keep(next)
      go('criteria')
    },
  })

  return (
    <form noValidate onSubmit={event => {
      event.preventDefault()
      setTried(true)
      if (name.trim()) save.mutate()
    }}>
      <Frame title="What should I call you?" stageHeight="high" inlineFooter
        stage={invite && <GuideStage opening says={`Hi, I’m Pip. Let’s get your own agent ready to talk to ${invite.first_name}’s.`} />}
        footer={<div className="space-y-3">
          <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
          <Button type="submit" size="lg" block busy={save.isPending} busyLabel="One moment">Continue</Button>
        </div>}>
        <TextField label="First name" value={name} maxLength={40} autoComplete="given-name" enterKeyHint="next"
          error={tried && !name.trim() ? 'Write your first name.' : undefined} onChange={event => setDraft(event.target.value)} />
        <ul aria-label="How this works" className="mt-5 space-y-2.5">
          {promise.map(([icon, text]) => (
            <li key={text} className="flex items-center gap-3 leading-snug">
              <span aria-hidden="true" className="grid size-9 shrink-0 place-items-center rounded-full bg-moss-100 text-moss-800"><Icon name={icon} size={19} /></span>
              {text}
            </li>
          ))}
        </ul>
      </Frame>
    </form>
  )
}

/** Saves a place, or takes it away. Used on its own screen and inside the plan. */
export function useArea(after?: () => void) {
  const keep = useKeepMe()
  return useMutation({
    mutationFn: (area_label: string) => call(api.PATCH('/v1/me', { body: { area_label } })),
    onSuccess: (next) => {
      keep(next)
      after?.()
    },
  })
}

export function Place() {
  const { me, go } = useFlow()
  const [area, setArea] = useState(me.area_label)
  const save = useArea(() => go('intention'))
  return (
    <Frame title="Where should I look?"
      intro="Choose a city and I look within a distance of it. Choose a province or country and I look everywhere in it. I share your place when I introduce you. You can hide it in Settings."
      footer={<div>
        <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
        <Button block size="lg" busy={save.isPending} busyLabel="Saving" onClick={() => save.mutate(area)}>
          {area ? 'Save and see the plan' : 'Continue without a place'}
        </Button>
      </div>}>
      <CityPicker value={area} onChange={setArea} />
    </Frame>
  )
}
