'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, DateField, Icon, TextField } from '@/components'
import { useSession } from '@/lib/auth/session'
import { SaveProblem } from '@/features/agent/look-panels'
import { useCatalog } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { Chips } from './chips'
import { useFlow, useKeepMe } from './flow'
import { Frame } from './frame'
import { browserLanguages, browserZone, clockIn, languageNames, LANGUAGES, matchZones, zoneName } from './places'

export function Welcome() {
  const { go } = useFlow()
  const { data: catalog } = useCatalog()
  const minutes = catalog?.personality_check.minutes
  const steps = [
    ['Answer a short personality check', `Everyday situations, one at a time${minutes ? `, about ${minutes} minutes` : ''}. Skip any you like.`],
    ['Meet the agent we suggest', 'Keep it or change it: looks, personality and name are up to you.'],
    ['Decide what it may share', 'You set this before it talks to anyone.'],
    ['Send it out to look for someone', 'A friend, a tennis partner, a mentor. You choose.'],
  ]
  return (
    <Frame
      title="Let’s find the agent that suits you"
      intro="It starts with a short personality check, because the agent we suggest depends on your answers."
      stageHeight="high"
      footer={<Button size="lg" block next="First, your name and birth date." onClick={() => go('you')}>Start</Button>}
    >
      <ol className="space-y-4">
        {steps.map(([title, text], index) => (
          <li key={title} className="flex gap-4">
            <span aria-hidden="true" className="display w-7 shrink-0 text-[1.75rem] text-clay-500">{index + 1}</span>
            <span><strong className="block">{title}</strong><span className="text-bark">{text}</span></span>
          </li>
        ))}
      </ol>
    </Frame>
  )
}

export function You() {
  const { signOut } = useSession()
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const [draft, setDraft] = useDraft<{ name: string; birth: string | null }>(`${me.id}.you`)
  const [tried, setTried] = useState(false)
  const confirmed = me.onboarding_step !== 'eligibility'
  const name = draft?.name ?? me.first_name
  const birth = confirmed ? (me.birth_date ?? null) : (draft?.birth ?? null)
  const save = useMutation({
    mutationFn: async () => {
      if (confirmed) return name.trim() === me.first_name ? me : call(api.PATCH('/v1/me', { body: { first_name: name.trim() } }))
      // An 18th birthday depends on where someone is.
      await call(api.PATCH('/v1/me', { body: { timezone: browserZone() } })).catch((error: unknown) => {
        if (isApiError(error) && error.retryable) throw error
      })
      return call(api.POST('/v1/me/eligibility', { body: { first_name: name.trim(), birth_date: birth! } }))
    },
    onSuccess: (next) => {
      setDraft(null)
      keep(next)
      go('place')
    },
  })

  if (isApiError(save.error) && save.error.code === 'under_age') {
    return (
      <Frame part="under-age" title="Alter is only for adults" intro="The birth date you entered means you are under 18, so we cannot let you in yet. We have not saved it." onBack={() => save.reset()}>
        <div className="space-y-6">
          <Button block size="lg" next="Use this only if you made a typing mistake." onClick={() => save.reset()}>Correct my birth date</Button>
          <Button variant="secondary" next="Takes you back to the sign-in page." onClick={() => void signOut()}>Sign out</Button>
        </div>
      </Frame>
    )
  }

  const problems = { name: name.trim() ? undefined : 'Write your first name.', birth: birth ? undefined : 'Enter your full birth date: day, month and year.' }
  const submit = () => {
    setTried(true)
    if (!problems.name && !problems.birth) save.mutate()
  }
  return (
    <form noValidate onSubmit={(event) => { event.preventDefault(); submit() }}>
      <Frame
        title={confirmed ? 'Your name' : 'First, who are you?'}
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Saving" next="Next: where you are.">Save and continue</Button>
          </div>
        }
      >
        <div className="space-y-7">
          <TextField label="First name" hint="Your agent calls you this. People it introduces you to see it too." value={name} maxLength={40} autoComplete="given-name" error={tried ? problems.name : undefined} onChange={(event) => setDraft({ name: event.target.value, birth: draft?.birth ?? null })} />
          {confirmed ? (
            <p className="flex gap-2.5 text-bark"><Icon name="lock" size={21} className="mt-0.5 shrink-0" />Your birth date is confirmed and cannot be changed here. Nobody else sees it.</p>
          ) : (
            <DateField label="Birth date" hint="Alter is for people aged 18 and over. Others may see an age range, never the date." birthday value={birth} error={tried ? problems.birth : undefined} onChange={(value) => setDraft({ name, birth: value })} />
          )}
        </div>
      </Frame>
    </form>
  )
}

type Point = NonNullable<Schemas['MeUpdate']['location']>
type PlaceDraft = { area: string; zone: string; languages: string[] }

export function Place({ onSkip }: { onSkip: () => void }) {
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const [draft, setDraft] = useDraft<PlaceDraft>(`${me.id}.place`)
  const [point, setPoint] = useState<Point | null>()
  const now: PlaceDraft = draft ?? {
    area: me.area_label,
    zone: me.timezone && me.timezone !== 'UTC' ? me.timezone : browserZone(),
    languages: me.languages.length ? languageNames(me.languages) : browserLanguages(),
  }
  const located = point === undefined ? Boolean(me.has_location) : point !== null
  const save = useMutation({
    mutationFn: (area: string) =>
      call(api.PATCH('/v1/me', { body: { area_label: area, timezone: now.zone, languages: now.languages, ...(point !== undefined && { location: point }) } })),
    onSuccess: (next, area) => {
      setDraft(null)
      if (!area && !next.has_location) onSkip()
      keep(next)
      go('check')
    },
  })
  const area = now.area.trim()
  return (
    <form noValidate onSubmit={(event) => { event.preventDefault(); save.mutate(area) }}>
      <Frame
        title="Where are you?"
        intro="Your agent uses this to find people close enough to meet, at times that suit you."
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Saving" next={area || located ? 'Next: the personality check.' : 'You have not given a place, so your agent will not know who is near you. You can add one later.'}>
              {area || located ? 'Save and continue' : 'Continue without a place'}
            </Button>
          </div>
        }
      >
        <div className="space-y-9">
          <TextField label="Town or neighbourhood" optional hint="Use a general area, not your address. People your agent suggests you to can see it." placeholder="Port Credit, Mississauga" value={now.area} maxLength={80} autoComplete="address-level2" onChange={(event) => setDraft({ ...now, area: event.target.value })} />
          <Locate located={located} onPoint={setPoint} />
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
function Locate({ located, onPoint }: { located: boolean; onPoint: (point: Point | null) => void }) {
  const [state, setState] = useState<'idle' | 'asking' | 'denied' | 'failed'>('idle')
  if (located) {
    return (
      <Banner tone="success" title="Your approximate position is included" action={<Button variant="secondary" onClick={() => { onPoint(null); setState('idle') }}>Remove my position</Button>}>
        It is rounded to about 1 km before we store it. Others only ever see a rough distance, such as “Within 10 km”.
      </Banner>
    )
  }
  const ask = () => {
    if (!('geolocation' in navigator)) return setState('failed')
    setState('asking')
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => {
        // Rounded here as well, so the exact position never leaves this device.
        onPoint({ lat: Math.round(coords.latitude * 100) / 100, lng: Math.round(coords.longitude * 100) / 100 })
        setState('idle')
      },
      (error) => setState(error.code === error.PERMISSION_DENIED ? 'denied' : 'failed'),
      { enableHighAccuracy: false, timeout: 15_000, maximumAge: 600_000 },
    )
  }
  return (
    <div className="space-y-3">
      <Button variant="secondary" busy={state === 'asking'} busyLabel="Waiting for your browser" onClick={ask} next="Optional. Lets your agent work out distances. Your browser asks for permission first, and we keep only a position rounded to about 1 km.">
        Add my approximate position
      </Button>
      {state === 'denied' && <Banner tone="warning" title="Your browser said no">Nothing was shared. The area you type still helps. To change your mind, allow location for this site in your browser settings and tap again.</Banner>}
      {state === 'failed' && <Banner tone="warning" title="We could not find your position">Try again in a moment, or carry on with just your area.</Banner>}
    </div>
  )
}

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
