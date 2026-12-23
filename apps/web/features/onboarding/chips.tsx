'use client'

import { useId, useState, type ReactNode } from 'react'
import { Button, ChoiceGroup, TextField } from '@/components'

type Props = {
  legend: ReactNode
  hint?: ReactNode
  /** Offered as taps. Anything chosen that is not here is added to the end. */
  suggestions: readonly string[]
  value: string[]
  onChange: (value: string[]) => void
  max: number
  /** Label of the field for something that is not offered. */
  addLabel: string
  addHint?: string
  compact?: boolean
  maxLength?: number
}

const same = (a: string, b: string) => a.localeCompare(b, undefined, { sensitivity: 'accent' }) === 0

/** Tap what fits, or write your own. */
export function Chips({ compact, legend, hint, suggestions, value, onChange, max, addLabel, addHint, maxLength = 40 }: Props) {
  const id = useId()
  const [writing, setWriting] = useState(!compact)
  const [text, setText] = useState('')
  const [problem, setProblem] = useState('')
  // Words added here stay on offer after they are switched off again.
  const [added, setAdded] = useState<string[]>([])
  const extra = [...new Set([...value, ...added])].filter((item) => !suggestions.some((known) => same(known, item)))

  function add() {
    const word = text.trim().replace(/\s+/g, ' ')
    if (!word) return setProblem('Write something first, then tap Add.')
    if (value.length >= max) return setProblem(`You have chosen ${max}, which is the most. Tap one above to remove it first.`)
    const known = [...suggestions, ...extra].find((item) => same(item, word)) ?? word
    setAdded((all) => [...all, known])
    if (!value.includes(known)) onChange([...value, known])
    setText('')
    setProblem('')
  }

  return (
    <div>
      <ChoiceGroup multiple hideLegend={compact} className={compact ? '[&_[data-choice]]:min-h-11 [&_[data-choice]]:px-3.5 [&_[data-choice]]:py-2 [&_[data-choice]]:text-[0.9375rem]' : undefined} max={compact && value.length < max ? undefined : max} layout="wrap" legend={legend} hint={hint} value={value} onChange={onChange} options={[...suggestions, ...extra].map((item) => ({ value: item, label: item }))} />
      {!writing ? <Button variant="quiet" icon="plus" onClick={() => setWriting(true)}>Add an interest</Button> : <div
        className="mt-4 grid grid-cols-[1fr_auto] items-end gap-2.5"
        onKeyDown={(event) => {
          if (event.key !== 'Enter' || !(event.target instanceof HTMLInputElement)) return
          event.preventDefault()
          add()
        }}
      >
        <TextField id={`${id}-add`} label={addLabel} hint={addHint} optional value={text} maxLength={maxLength} autoComplete="off" enterKeyHint="done" onChange={(event) => { setText(event.target.value); setProblem('') }} />
        <Button variant="secondary" icon="plus" className="min-h-14" onClick={add}>Add</Button>
        {problem && <p role="alert" className="col-span-2 text-[0.9375rem] font-bold text-clay-600">{problem}</p>}
      </div>}
    </div>
  )
}
