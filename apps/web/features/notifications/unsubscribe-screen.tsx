'use client'

import { useMutation } from '@tanstack/react-query'
import { Banner, Brand, Button, ButtonLink } from '@/components'
import { api, call } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'

/**
 * Works without signing in. It asks for one click instead of acting on load, because
 * mail programs open links by themselves to check them.
 */
export function UnsubscribeScreen({ token }: { token: string }) {
  const stop = useMutation({ mutationFn: () => call(api.POST('/v1/unsubscribe/{token}', { params: { path: { token } } })) })
  const invalid = isApiError(stop.error) && stop.error.status === 404
  return (
    <main id="content" className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-6 px-6 py-12">
      <Brand />
      <div role="status" className="space-y-4">
        <h1 className="display text-[2.5rem] sm:text-[3.25rem]">{stop.isSuccess ? 'Emails are off' : invalid ? 'This link does not work' : 'Stop emails from Alter?'}</h1>
        <p className="text-[1.125rem]">
          {stop.isSuccess ? 'We will not email you notifications any more. You still get the emails you ask for when signing in, such as a new password.'
            : invalid ? 'It may be cut off or no longer valid. You can turn emails off in Settings, under Notifications and emails.'
              : 'Your account, your agent and your chats stay as they are. Notifications wait for you inside Alter.'}
        </p>
      </div>
      {stop.isError && !invalid && <Banner tone="problem">{errorMessage(stop.error)}</Banner>}
      {stop.isSuccess || invalid
        ? <ButtonLink href="/settings/notifications" variant="secondary" next="You may need to sign in." className="self-start">{stop.isSuccess ? 'Turn them on again or choose which' : 'Go to notification settings'}</ButtonLink>
        : <Button size="lg" className="self-start" busy={stop.isPending} busyLabel="Stopping" onClick={() => stop.mutate()}>Stop all notification emails</Button>}
    </main>
  )
}
