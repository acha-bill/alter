'use client'

import { Button, ConfirmAction, Icon } from '@/components'
import { useCategories } from '@/features/connections/use-connections'
import { errorMessage } from '@/lib/api/errors'
import type { Me } from '@/lib/me'
import { Saved } from './saved'
import { useUpdateMe } from './use-settings'

export function Dating({ me }: { me: Me }) {
  const save = useUpdateMe()
  const { categories } = useCategories()
  const notice = categories.find(({ id }) => id === 'dating')?.notice
  if (me.dating_opt_in) {
    return (
      <>
        <p className="text-[1.125rem]"><strong>Dating is on.</strong> You can start an intention to date, and people who also turned it on can be suggested to you.</p>
        <ConfirmAction
          trigger={(open) => <Button variant="secondary" onClick={open}>Turn dating off</Button>}
          title="Turn dating off?"
          consequence={
            <ul className="list-disc space-y-1.5 pl-5 marker:text-clay-400">
              <li>Your dating intentions are paused at once.</li>
              <li>Dating suggestions you have not both agreed to are closed. The other person is not told why.</li>
              <li>People you are already connected to stay, with your chats.</li>
              <li>Everything that is not about dating carries on.</li>
            </ul>
          }
          confirmLabel="Turn dating off"
          cancelLabel="Leave it on"
          errorMessage={errorMessage}
          onConfirm={() => save.mutateAsync({ dating_opt_in: false })}
        />
        <Saved save={save}>Saved. Dating is on.</Saved>
      </>
    )
  }
  return (
    <>
      <p className="text-[1.125rem]"><strong>Dating is off.</strong> Your agent never looks for dates, and nobody can be suggested to you for dating.</p>
      <p className="flex gap-3 rounded-lg bg-oat p-4.5"><Icon name="info" className="mt-0.5 shrink-0" /><span>{notice ?? 'You must be 18 or over and have a confirmed email address. Only people who also turned on dating can be suggested.'}</span></p>
      <Button busy={save.isPending} busyLabel="Turning it on" next="Nothing is searched until you start an intention to date." onClick={() => save.mutate({ dating_opt_in: true })}>Turn dating on</Button>
      <Saved save={{ ...save, isError: save.isError && Boolean(save.variables?.dating_opt_in) }}>Saved. Dating is off.</Saved>
      {!me.email_verified && <p className="text-bark">Your email address is not confirmed yet. Open the link we sent you first.</p>}
    </>
  )
}
