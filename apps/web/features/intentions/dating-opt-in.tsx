'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button, Icon } from '@/components'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { Problem } from './parts'

/** Shown before anything about dating is asked or searched. Nothing is on until the button is pressed. */
export function DatingOptIn({ notice, onDone, onCancel }: { notice?: string | null; onDone: () => void; onCancel: () => void }) {
  const queries = useQueryClient()
  const turnOn = useMutation({
    mutationFn: () => call(api.PATCH('/v1/me', { body: { dating_opt_in: true } })),
    onSuccess: (me) => {
      queries.setQueryData(keys.me, me)
      onDone()
    },
  })
  return (
    <section aria-labelledby="dating" className="rounded-xl bg-paper p-5 shadow-lift sm:p-8">
      <span className="grid size-13 place-items-center rounded-full bg-clay-100 text-clay-700"><Icon name="lock" size={26} /></span>
      <h2 id="dating" className="display mt-4 text-[1.875rem]">Allow romantic introductions?</h2>
      <p className="mt-3 text-[1.125rem]">
        {notice ?? 'You must be 18 or over and have a confirmed email address. Both people must allow romantic introductions.'}
      </p>
      <p className="mt-3 text-bark">You can stop these introductions in Settings at any time. Your other searches stay the same.</p>
      <div className="mt-6 space-y-4">
        {turnOn.isError && <Problem>{errorMessage(turnOn.error)}</Problem>}
        <div className="flex flex-col items-start gap-4 sm:flex-row sm:gap-6">
          <Button busy={turnOn.isPending} busyLabel="Turning it on" onClick={() => turnOn.mutate()} next="You can be suggested to others who agree, and this search continues.">Allow romantic introductions</Button>
          <Button variant="secondary" onClick={onCancel} next="You go back and choose something else.">Keep them off</Button>
        </div>
      </div>
    </section>
  )
}
