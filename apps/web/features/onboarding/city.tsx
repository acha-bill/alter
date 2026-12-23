'use client'

import { useQuery } from '@tanstack/react-query'
import { useMemo, useState } from 'react'
import { Button, TextField } from '@/components'
import { api, call } from '@/lib/api/client'

type Directory = Record<string, number[]>
const fold = (text: string) => text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase().trim()

// Suggest nearby city centres, never infer a boundary or save a result automatically.
export function nearbyCities(places: Directory, lat: number, lng: number) {
  const cosine = Math.cos(lat * Math.PI / 180)
  const near: { label: string; distance: number }[] = []
  for (const [label, [y, x]] of Object.entries(places)) {
    if (y === undefined || x === undefined || Math.abs(lat - y) > 0.9) continue
    const delta = Math.abs(lng - x)
    const distance = Math.hypot(lat - y, Math.min(delta, 360 - delta) * cosine)
    if (distance <= 0.9) near.push({ label, distance })
  }
  return near.sort((a, b) => a.distance - b.distance).slice(0, 3).map(item => item.label)
}

export function CityPicker({ value, onChange }: { value: string; onChange: (label: string) => void }) {
  const [text, setText] = useState('')
  const [near, setNear] = useState<string[]>()
  const [asking, setAsking] = useState(false)
  const [failed, setFailed] = useState(false)
  const directory = useQuery({
    queryKey: ['places'], staleTime: Infinity,
    queryFn: ({ signal }) => call(api.GET('/v1/places', { signal })),
  })
  const labels = useMemo(() => Object.keys(directory.data ?? {}).map(label => ({ label, key: fold(label) })), [directory.data])
  const phrase = fold(text)
  const choices = near ?? (phrase.length < 2 ? [] : labels.filter(row => row.key.startsWith(phrase))
    .sort((a, b) => a.key.length - b.key.length).slice(0, 6).map(row => row.label))
  const locate = () => {
    setFailed(false)
    setText('')
    setNear(undefined)
    if (!navigator.geolocation) return setFailed(true)
    setAsking(true)
    const places = directory.data!
    navigator.geolocation.getCurrentPosition(({ coords }) => {
      setAsking(false)
      setNear(nearbyCities(places, coords.latitude, coords.longitude))
    }, () => { setAsking(false); setFailed(true) }, { enableHighAccuracy: false, timeout: 10000, maximumAge: 300000 })
  }
  return (
    <div className="space-y-3">
      {value ? <div className="rounded-lg bg-moss-100 p-4">
        <p className="font-bold">{value}</p>
        <Button variant="quiet" onClick={() => onChange('')}>Remove this place</Button>
      </div> : <>
        <TextField label="City, province or country" optional type="search" value={text} disabled={asking} autoComplete="off"
          hint="Type at least two letters, then tap a place. Only the name you choose appears on your profile."
          onKeyDown={event => { if (event.key === 'Enter') event.preventDefault() }}
          onChange={event => { setText(event.target.value); setFailed(false); setNear(undefined) }} />
        <Button variant="secondary" block busy={asking} busyLabel="Finding nearby cities" disabled={!directory.data} onClick={locate}>Suggest my city</Button>
        <p className="text-sm text-bark">Your device checks your location once. Coordinates stay on this device.</p>
        {directory.isError ? <Button variant="quiet" onClick={() => void directory.refetch()}>Retry loading places</Button> :
          <p role="status" className="font-bold">{failed ? 'I couldn’t find your city. Try typing it above.' : near || phrase.length >= 2 ?
            directory.isPending ? 'Loading places…' : !choices.length ? 'No match. Try your province or country instead.' : near ? 'Which city is yours?' : 'Choose a place' : ''}</p>}
        {choices.map(label => <Button key={label} block variant="secondary" onClick={() => {
          setText(''); setNear(undefined); onChange(label)
        }}>{label}</Button>)}
      </>}
      <p className="text-sm text-bark">Place names and city centres from <a className="link" href="https://www.geonames.org/" rel="noreferrer" target="_blank">GeoNames</a> (<a className="link" href="https://creativecommons.org/licenses/by/4.0/" target="_blank" rel="noreferrer">CC BY 4.0</a>), filtered and rounded.</p>
    </div>
  )
}
