'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, TextField } from '@/components'
import { CityPicker } from './city'
import { SaveProblem } from '@/features/agent/look-panels'
import { useDraft } from '@/features/agent/draft'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { useFlow, useKeepMe } from './flow'
import { Frame } from './frame'

export function You() {
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const [draft, setDraft] = useDraft<{ name: string; place?: string }>(`${me.id}.you`)
  const [tried, setTried] = useState(false)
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
    onSuccess: (next) => {
      setDraft(null)
      keep(next)
      go('about')
    },
  })

  return (
    <form noValidate onSubmit={event => {
      event.preventDefault()
      setTried(true)
      if (name.trim()) save.mutate()
    }}>
      <Frame title="What should I call you?" stageHeight="high" inlineFooter
        intro="First, tell me a little about yourself. Then we’ll set up your first intent together."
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
      go(me.onboarding_step === 'intention' ? 'intention' : 'about')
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
