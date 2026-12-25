'use client'

import { useState, type ReactNode } from 'react'
import { ChoiceGroup, TextField } from '@/components'

// A choice of ours beside the given answers. It cannot be typed.
const OTHER = '\u0000other'

/** One answer: a tap when the question has answers to choose from, with the member's own words as the last choice. */
export function AnswerField({ legend, options, value, onChange, hint, error }: {
  legend: string
  options: readonly string[]
  value: string
  onChange: (value: string) => void
  hint?: ReactNode
  error?: string
}) {
  const [other, setOther] = useState(false)
  const writing = other || !!value && !options.includes(value)
  if (!options.length) return <TextField label={legend} hint={hint} value={value} maxLength={120} autoComplete="off" onChange={event => onChange(event.target.value)} error={error} />
  return (
    <div className="space-y-3">
      <ChoiceGroup layout="wrap" legend={legend} hint={hint} value={writing ? OTHER : value}
        options={[...options.map(option => ({ value: option, label: option })), { value: OTHER, label: 'Something else' }]}
        onChange={next => {
          setOther(next === OTHER)
          onChange(next === OTHER ? '' : next)
        }} />
      {writing && <TextField label="In your own words" value={value} maxLength={120} autoComplete="off" onChange={event => {
        setOther(true)
        onChange(event.target.value)
      }} error={error} />}
    </div>
  )
}
