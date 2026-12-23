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
      <h2 id="dating" className="display mt-4 text-[1.875rem]">Dating is off. Do you want to turn it on?</h2>
      <p className="mt-3 text-[1.125rem]">
        {notice ?? 'You must be 18 or over and have a confirmed email address. Only people who also turned on dating can be suggested. Accepting any other introduction never turns on dating.'}
      </p>
      <p className="mt-3 text-bark">You can turn it off again at any time in Settings. Your other intentions stay as they are.</p>
      <div className="mt-6 space-y-4">
        {turnOn.isError && <Problem>{errorMessage(turnOn.error)}</Problem>}
        <div className="flex flex-col items-start gap-4 sm:flex-row sm:gap-6">
          <Button busy={turnOn.isPending} busyLabel="Turning it on" onClick={() => turnOn.mutate()} next="Dating is on, and you carry on with this search.">Turn on dating</Button>
          <Button variant="secondary" onClick={onCancel} next="You go back and choose something else.">Leave dating off</Button>
        </div>
      </div>
    </section>
  )
}
