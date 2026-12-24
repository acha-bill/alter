'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Banner, Button, ButtonLink, ConfirmAction, useToast } from '@/components'
import { SignOutButton } from '@/features/auth/sign-out'
import { authClient } from '@/lib/auth/client'
import { useSession } from '@/lib/auth/session'
import { disablePush, revokeDevicePush } from '@/lib/push'
import { Part } from './sections'

async function signOut(scope: 'others' | 'global') {
  const cleanup = await Promise.allSettled([
    revokeDevicePush(scope === 'global' ? 'all' : 'others'),
    ...(scope === 'global' ? [disablePush(false)] : []),
  ])
  // The notifications API and the sign-in service can fail independently.
  const signedOut = await authClient().then((client) => client.auth.signOut({ scope })).then(({ error }) => !error, () => false)
  return { signedOut, alertsOff: cleanup.every((result) => result.status === 'fulfilled') }
}

export function Devices({ googleOnly }: { googleOnly: boolean }) {
  const client = useQueryClient()
  const { signOut: signOutHere } = useSession()
  const toast = useToast()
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
        <p>If you used Say Hi For Me on a shared or lost device, sign it out and stop its push notifications here. A page that is already open there can keep working for up to an hour.</p>
        <Button variant="secondary" busy={others.isPending} busyLabel="Signing them out" onClick={() => others.mutate()}>Sign out my other devices</Button>
        {others.data && (
          others.data.signedOut && others.data.alertsOff
            ? <p role="status" className="font-bold text-moss-700">Other devices are signed out and their push notifications are off.</p>
            : <Banner tone="problem" title={others.data.signedOut ? 'Other devices are signed out' : 'We couldn’t sign out your other devices'}>
                {others.data.alertsOff ? 'Their push notifications are off.' : 'Other devices may still receive alerts.'} Check your connection and try again.
              </Banner>
        )}
      </Part>
      <Part title="This device">
        <SignOutButton />
        <ConfirmAction
          trigger={(open) => <Button variant="quiet" onClick={open}>Sign out everywhere, here too</Button>}
          title="Sign out everywhere?"
          consequence="This turns off push notifications and signs you out on each device. If you’re offline, we can only sign you out here. Your agent keeps working."
          confirmLabel="Sign out everywhere"
          cancelLabel="Stay signed in"
          errorMessage={() => 'We couldn’t confirm sign-out. Check your connection and try again.'}
          onConfirm={async () => {
            const { signedOut, alertsOff } = await signOut('global')
            if (!signedOut) await signOutHere()
            if (!alertsOff || !signedOut) {
              const status = signedOut ? 'You’re signed out.' : 'You’re signed out here. Other devices may still be signed in.'
              const alerts = alertsOff ? 'Push notifications are off.' : 'Other devices may still receive alerts.'
              toast({ tone: 'problem', message: status + ' ' + alerts + ' Sign back in to try again.' })
            }
            client.clear()
          }}
        />
      </Part>
    </>
  )
}
