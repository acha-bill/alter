'use client'

import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Button, TextField } from '@/components'
import { api, call } from '@/lib/api/client'
import { shortPlace } from '@/lib/place'

const fold = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().trim()

export function CityPicker({ value, needed, onChange }: { value: string; /** Something is waiting for it, so it is not marked optional. */ needed?: boolean; onChange: (label: string) => void }) {
  const [text, setText] = useState('')
  const directory = useQuery({
    queryKey: ['places'], staleTime: Infinity,
    queryFn: ({ signal }) => call(api.GET('/v1/places', { signal })),
  })
  const labels = useMemo(() => Object.entries(directory.data ?? {}).map(([label, centre]) => ({ label, key: fold(label), wide: !centre.length })), [directory.data])
  const phrase = fold(text)
  const choices = phrase.length < 2 ? [] : labels.filter(row => row.key.startsWith(phrase))
    .sort((a, b) => a.key.length - b.key.length).slice(0, 6)
  return (
    <div className="space-y-2">
      {value ? <div className="flex items-center justify-between gap-2 rounded-lg bg-moss-100 py-1 pl-4">
        <p className="font-bold">{value}</p>
        <Button variant="quiet" onClick={() => onChange('')}>Remove this place</Button>
      </div> : <>
        <TextField label="City, province or country" optional={!needed} type="search" value={text} autoComplete="off"
          placeholder="Such as Toronto or Ontario"
          onKeyDown={event => { if (event.key === 'Enter') event.preventDefault() }}
          onChange={event => setText(event.target.value)} />
        {directory.isError ? <Button variant="quiet" onClick={() => void directory.refetch()}>Retry loading places</Button> :
          <p role="status" className="text-sm text-bark">{!phrase ? '' : phrase.length < 2 ? 'Type one more letter.' :
            directory.isPending ? 'Looking up places…' : !choices.length ? 'No place starts with that. Check the spelling, or try your province or country.' : 'Tap a place to select it.'}</p>}
        {choices.map(({ label, wide }) => <Button key={label} block variant="secondary" onClick={() => {
          setText(''); onChange(label)
        }}><span>{label}{wide && <span className="block text-sm font-normal text-bark">All of {shortPlace(label)}</span>}</span></Button>)}
      </>}
    </div>
  )
}
