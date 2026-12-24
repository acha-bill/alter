'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button, ButtonLink, ConfirmAction } from '@/components'
import { SignOutButton } from '@/features/auth/sign-out'
import { authClient } from '@/lib/auth/client'
import { Saved } from './saved'
import { Part } from './sections'

async function signOut(scope: 'others' | 'global') {
  const { error } = await (await authClient()).auth.signOut({ scope })
  if (error) throw error
}

export function Devices({ googleOnly }: { googleOnly: boolean }) {
  const client = useQueryClient()
  const others = useMutation({ mutationFn: () => signOut('others') })
  return (
    <>
      {googleOnly ? (
        <Part title="Sign in with Google">
          <p>Use your Google Account to sign in to Say Hi For Me. You can change your password in your Google Account settings.</p>
        </Part>
      ) : (
        <Part title="Password">
          <p>Choosing a new password also signs you out on your other devices.</p>
          <ButtonLink href="/reset-password" variant="secondary">Change my password</ButtonLink>
        </Part>
      )}
      <Part title="Other devices">
        <p>If you used Say Hi For Me on a shared or lost device, sign it out from here. A page that is already open there can keep working for up to an hour.</p>
        <Button variant="secondary" busy={others.isPending} busyLabel="Signing them out" onClick={() => others.mutate()}>Sign out my other devices</Button>
        <Saved save={{ ...others, isPending: false }}>Done. This is the only device still signed in.</Saved>
      </Part>
      <Part title="This device">
        <SignOutButton />
        <ConfirmAction
          trigger={(open) => <Button variant="quiet" onClick={open}>Sign out everywhere, here too</Button>}
          title="Sign out everywhere?"
          consequence="You’ll need to sign in again on each device. Your agent keeps working in the meantime."
          confirmLabel="Sign out everywhere"
          cancelLabel="Stay signed in"
          errorMessage={() => 'We could not reach the sign-in service. Nothing was signed out. Try again in a moment.'}
          onConfirm={async () => { await signOut('global'); client.clear() }}
        />
      </Part>
    </>
  )
}
