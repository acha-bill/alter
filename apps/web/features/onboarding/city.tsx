'use client'

import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Button, TextField } from '@/components'
import { api, call } from '@/lib/api/client'

const fold = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().trim()

export function CityPicker({ value, onChange }: { value: string; onChange: (label: string) => void }) {
  const [text, setText] = useState('')
  const directory = useQuery({
    queryKey: ['places'], staleTime: Infinity,
    queryFn: ({ signal }) => call(api.GET('/v1/places', { signal })),
  })
  const labels = useMemo(() => Object.keys(directory.data ?? {}).map(label => ({ label, key: fold(label) })), [directory.data])
  const phrase = fold(text)
  const choices = phrase.length < 2 ? [] : labels.filter(row => row.key.startsWith(phrase))
    .sort((a, b) => a.key.length - b.key.length).slice(0, 6)
  return (
    <div className="space-y-2">
      {value ? <div className="flex items-center justify-between gap-2 rounded-lg bg-moss-100 py-1 pl-4">
        <p className="font-bold">{value}</p>
        <Button variant="quiet" onClick={() => onChange('')}>Remove this place</Button>
      </div> : <>
        <TextField label="City, province or country" optional type="search" value={text} autoComplete="off"
          placeholder="Search for a place"
          onKeyDown={event => { if (event.key === 'Enter') event.preventDefault() }}
          onChange={event => setText(event.target.value)} />
        {directory.isError ? <Button variant="quiet" onClick={() => void directory.refetch()}>Retry loading places</Button> :
          <p role="status" className="text-sm text-bark">{!phrase ? '' : phrase.length < 2 ? 'Type one more letter.' :
            directory.isPending ? 'Looking up places…' : !choices.length ? 'Try your province or country instead.' : 'Tap your place to select it.'}</p>}
        {choices.map(({ label }) => <Button key={label} block variant="secondary" onClick={() => {
          setText(''); onChange(label)
        }}>{label}</Button>)}
      </>}
      {(phrase || value) && <p className="text-xs text-bark">Places adapted from <a className="link" href="https://www.geonames.org/" rel="noreferrer" target="_blank">GeoNames</a> · <a className="link" href="https://creativecommons.org/licenses/by/4.0/" target="_blank" rel="noreferrer">CC BY 4.0</a></p>}
    </div>
  )
}
