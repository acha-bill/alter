'use client'

import { ChoiceGroup } from '@/components'
import { PersonPicture } from '@/features/connections/person'
import type { Connection } from '@/features/connections/use-connections'

/** Tap to choose from the member's own connections. Nobody else can be invited. */
export function PickPeople({ connections, value, onChange, max, legend, hint, error }: {
  connections: readonly Connection[]
  value: string[]
  onChange: (ids: string[]) => void
  max: number
  legend: string
  hint: string
  error?: string
}) {
  return (
    <ChoiceGroup
      multiple
      legend={legend}
      hint={hint}
      value={value}
      onChange={onChange}
      max={max}
      error={error}
      options={connections.map(({ id, person }) => ({
        value: id,
        label: person.test_member ? `${person.first_name} (test member)` : person.first_name,
        description: person.headline || person.area_label || undefined,
        media: <PersonPicture person={person} size={44} />,
      }))}
    />
  )
}
