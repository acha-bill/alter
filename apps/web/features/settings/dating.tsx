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
        <p className="text-[1.125rem]"><strong>Romantic introductions are on.</strong> Your agent can suggest someone only if they also allow these introductions.</p>
        <ConfirmAction
          trigger={(open) => <Button variant="secondary" onClick={open}>Stop romantic introductions</Button>}
          title="Stop romantic introductions?"
          consequence={
            <ul className="list-disc space-y-1.5 pl-5 marker:text-clay-400">
              <li>Your relationship searches pause immediately.</li>
              <li>Pending romantic introductions close. The other person is not told why.</li>
              <li>People you are already connected to stay, with your chats.</li>
              <li>Your other searches continue.</li>
            </ul>
          }
          confirmLabel="Stop romantic introductions"
          cancelLabel="Leave it on"
          errorMessage={errorMessage}
          onConfirm={() => save.mutateAsync({ dating_opt_in: false })}
        />
        <Saved save={save}>Saved. Romantic introductions are on.</Saved>
      </>
    )
  }
  return (
    <>
      <p className="text-[1.125rem]"><strong>Romantic introductions are off.</strong> Your agent won’t suggest you to anyone looking for a relationship.</p>
      <p className="flex gap-3 rounded-lg bg-oat p-4.5"><Icon name="info" className="mt-0.5 shrink-0" /><span>{notice ?? 'You must be 18 or over and have a confirmed email address. Both people must allow romantic introductions.'}</span></p>
      <Button busy={save.isPending} busyLabel="Turning it on" next="You can start a relationship search and be suggested to others who also agree." onClick={() => save.mutate({ dating_opt_in: true })}>Allow romantic introductions</Button>
      <Saved save={{ ...save, isError: save.isError && Boolean(save.variables?.dating_opt_in) }}>Saved. Romantic introductions are off.</Saved>
      {!me.email_verified && <p className="text-bark">Your email address is not confirmed yet. Open the link we sent you first.</p>}
    </>
  )
}
