'use client'

import Link from 'next/link'
import { useState } from 'react'
import { Button } from '@/components'
import { CityPicker } from '@/features/onboarding/city'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { useUpdateMe } from './use-settings'

export function Area({ me }: { me: Me }) {
  const save = useUpdateMe()
  const [draft, setDraft] = useState<string>()
  const area = draft ?? me.area_label
  return (
    <form className="space-y-4" onSubmit={event => {
      event.preventDefault()
      if (area !== me.area_label && !save.isPending) save.mutate({ area_label: area }, { onSuccess: () => setDraft(undefined) })
    }}>
      <fieldset disabled={save.isPending} className="min-w-0">
        <CityPicker value={area} onChange={label => { setDraft(label); save.reset() }} />
      </fieldset>
      <p className="text-bark">With a city, your agent looks within a distance of its centre. With a province or country, it looks everywhere in it. Location sharing starts on. You can turn it off in <Link className="link" href="/settings/sharing">What I share</Link>.</p>
      <Button type="submit" block busy={save.isPending} busyLabel="Saving" disabled={area === me.area_label}>
        {area || !me.area_label ? 'Save location' : 'Remove saved location'}
      </Button>
      <Saved save={save}>{me.area_label ? 'Location saved.' : 'Location removed.'}</Saved>
    </form>
  )
}
