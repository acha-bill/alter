'use client'

import { useState } from 'react'
import { Button, ChoiceGroup, TextField } from '@/components'
import { Chips } from '@/features/onboarding/chips'
import { browserZone, clockIn, languageNames, LANGUAGES, matchZones, zoneName } from '@/features/onboarding/places'
import { useNow } from '@/features/plans/use-now'
import { CityPicker } from '@/features/onboarding/city'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { Part } from './sections'
import { useUpdateMe } from './use-settings'

export function Area({ me }: { me: Me }) {
  return (
    <>
      <Name me={me} />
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
      <CityPicker value={area} onChange={label => { setArea(label); save.reset() }} />
      <Button type="submit" variant="secondary" busy={save.isPending} busyLabel="Saving" disabled={area.trim() === me.area_label}>Save area</Button>
      <Saved save={save}>{me.area_label ? `Saved. People see “${me.area_label}”.` : 'Saved. People see no area.'}</Saved>
    </form>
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
