'use client'

import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, TextField } from '@/components'
import { Chips } from '@/features/onboarding/chips'
import { browserZone, clockIn, languageNames, LANGUAGES, matchZones, zoneName } from '@/features/onboarding/places'
import { useNow } from '@/features/plans/use-now'
import { ApiError, errorMessage } from '@/lib/api/errors'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { Part } from './sections'
import { useUpdateMe } from './use-settings'

export function Area({ me }: { me: Me }) {
  return (
    <>
      <Name me={me} />
      <Location me={me} />
      <Languages me={me} />
      <Zone me={me} />
    </>
  )
}

function Name({ me }: { me: Me }) {
  const save = useUpdateMe()
  const [area, setArea] = useState(me.area_label)
  return (
    <form noValidate className="space-y-3" onSubmit={(event) => { event.preventDefault(); save.mutate({ area_label: area.trim() }) }}>
      <TextField label="Your area" optional hint="A town or neighbourhood, such as “Leslieville, Toronto”. People you are suggested to see it. Never a street address." maxLength={80} autoComplete="off" value={area} onChange={(event) => { setArea(event.target.value); save.reset() }} />
      <Button type="submit" variant="secondary" busy={save.isPending} busyLabel="Saving" disabled={area.trim() === me.area_label}>Save area</Button>
      <Saved save={save}>{me.area_label ? `Saved. People see “${me.area_label}”.` : 'Saved. People see no area.'}</Saved>
    </form>
  )
}

const locate = () => new Promise<{ lat: number; lng: number }>((resolve, reject) => {
  if (!('geolocation' in navigator)) return reject(new ApiError(422, 'no_location', 'This browser cannot share a location. Your area name still works.'))
  navigator.geolocation.getCurrentPosition(
    ({ coords }) => resolve({ lat: coords.latitude, lng: coords.longitude }),
    (error) => reject(new ApiError(422, 'no_location', error.code === error.PERMISSION_DENIED ? 'Your browser did not allow it. You can change that in the browser’s site settings, or carry on with your area name only.' : 'Your device could not find where it is. Try again in a moment.')),
    { timeout: 15_000, maximumAge: 600_000 },
  )
})

function Location({ me }: { me: Me }) {
  const save = useUpdateMe()
  const find = useMutation({ mutationFn: async () => save.mutateAsync({ location: await locate() }) })
  return (
    <Part title="Distance">
      <p>{me.has_location ? 'Your agent knows roughly where you are, to within about 1 km. Others only see a rough distance, such as “within 5 km”.' : 'Your agent does not know where you are, so it cannot tell how far away people live.'}</p>
      <div className="flex flex-wrap gap-3">
        <Button variant="secondary" busy={find.isPending} busyLabel="Finding you" onClick={() => find.mutate()}>{me.has_location ? 'Update from this device' : 'Use this device’s location'}</Button>
        {me.has_location && <Button variant="quiet" disabled={save.isPending} onClick={() => { find.reset(); save.mutate({ location: null }) }}>Forget my location</Button>}
      </div>
      {!me.has_location && <p className="text-[0.9375rem] text-bark">Your browser asks you first. We round it before we store it, and we never follow you.</p>}
      {find.isError && !save.isError ? <Banner tone="problem">{errorMessage(find.error)}</Banner> : <Saved save={save}>{me.has_location ? 'Saved, rounded to about 1 km.' : 'Your location is deleted.'}</Saved>}
    </Part>
  )
}

function Languages({ me }: { me: Me }) {
  const save = useUpdateMe()
  const languages = languageNames(save.isPending ? (save.variables.languages ?? me.languages) : me.languages)
  return (
    <Part>
      <Chips legend="Languages you can chat in" hint="Your agent looks for people who share at least one. Each tap is saved." suggestions={LANGUAGES} value={languages} onChange={(next) => !save.isPending && save.mutate({ languages: next })} max={10} addLabel="Another language" />
      <Saved save={save}>{me.languages.length ? `Saved: ${languages.join(', ')}.` : 'Saved. No languages chosen.'}</Saved>
    </Part>
  )
}

function Zone({ me }: { me: Me }) {
  const save = useUpdateMe()
  const now = useNow()
  const [search, setSearch] = useState('')
  const here = browserZone()
  const found = matchZones(search)
  const choose = (timezone: string) => save.mutate({ timezone }, { onSuccess: () => setSearch('') })
  return (
    <Part title="Time zone">
      <p><strong>{zoneName(me.timezone)}</strong>, where it is {clockIn(me.timezone, now)} now. Daily emails and quiet hours follow it.</p>
      {here !== me.timezone && <Button variant="secondary" busy={save.isPending} onClick={() => choose(here)}>Use this device’s: {zoneName(here)}</Button>}
      <TextField label="Look for another city" optional type="search" autoComplete="off" value={search} onChange={(event) => { setSearch(event.target.value); save.reset() }} />
      {found.length > 0 && <ChoiceGroup legend="Cities that match" value={me.timezone} onChange={choose} options={found.map((zone) => ({ value: zone, label: zoneName(zone), description: `${clockIn(zone, now)} now` }))} />}
      {search.trim().length > 1 && !found.length && <p role="status" className="text-bark">No city matches. Try a larger city in the same time zone.</p>}
      <Saved save={save}>{`Saved. Your time zone is ${zoneName(me.timezone)}.`}</Saved>
    </Part>
  )
}
