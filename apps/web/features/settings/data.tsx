'use client'

import { useMutation } from '@tanstack/react-query'
import { Button } from '@/components'
import { isoDay } from '@/features/plans/when'
import { api, call } from '@/lib/api/client'
import { Saved } from './saved'

export function Data() {
  const download = useMutation({
    mutationFn: async () => {
      const everything = await call(api.GET('/v1/me/export'))
      const url = URL.createObjectURL(new Blob([JSON.stringify(everything, null, 2)], { type: 'application/json' }))
      Object.assign(document.createElement('a'), { href: url, download: `alter-my-data-${isoDay(new Date())}.json` }).click()
      setTimeout(() => URL.revokeObjectURL(url), 60_000)
    },
  })
  return (
    <>
      <div className="space-y-3">
        <p>One file with everything we keep about you:</p>
        <ul className="list-disc space-y-1.5 pl-5 marker:text-clay-400">
          <li>Your profile, settings and personality result</li>
          <li>Your agent, its memories and what you wrote to it</li>
          <li>Your intentions, introductions, plans and groups</li>
          <li>The messages you wrote</li>
        </ul>
        <p className="text-bark">Other people appear by first name only. What they wrote is theirs, so it is left out, and so are reports about you.</p>
      </div>
      <div className="space-y-3">
        <Button icon="lock" busy={download.isPending} busyLabel="Collecting your data" next="It is saved on this device as a JSON file, which any text editor opens. Keep it somewhere private." onClick={() => download.mutate()}>Download my data</Button>
        <Saved save={{ ...download, isPending: false }}>Your file is in this device’s downloads.</Saved>
      </div>
    </>
  )
}
