'use client'

import { disablePush } from '@/lib/push'
import { Button, ButtonLink, ConfirmAction } from '@/components'
import { api, call } from '@/lib/api/client'
import { clearStoredSession } from '@/lib/auth/client'
import { errorMessage } from '@/lib/api/errors'
import type { Me } from '@/lib/me'
import { Part } from './sections'

async function deleteAccount() {
  // The API ends the session at once, which can take this page and its dialog away before
  // we move on. A dialog that goes away steps back in history, and that would cancel the
  // move, so it gives up its history entry first and gets it back if nothing was deleted.
  const state = window.history.state as Record<string, unknown> | null
  window.history.replaceState({ ...state, alterDialog: undefined }, '')
  try {
    await call(api.DELETE('/v1/me', { body: { confirm: 'DELETE' } }))
  } catch (error) {
    window.history.replaceState(state, '')
    throw error
  }
  // Not the ordinary sign-out: that page says the agent keeps working. Loading a new page
  // also drops everything this tab still remembers.
  await disablePush(false).catch(() => undefined)
  await clearStoredSession()
  window.location.replace('/account-deleted')
  await new Promise(() => {})
}

export function DeleteAccount({ me }: { me: Me }) {
  return (
    <>
      <Part title="What is erased">
        <ul className="list-disc space-y-2 pl-5 marker:text-clay-400">
          <li>Your sign-in, profile and photo</li>
          <li>Your agent, its memories and everything you told it</li>
          <li>Your intentions and introductions</li>
          <li>Your chats with one other person. <strong>They disappear for that person too.</strong></li>
          {me.plan === 'premium' && <li>Your Premium subscription, which is cancelled at once. The rest of the month is not refunded by this page.</li>}
        </ul>
      </Part>
      <Part title="What stays">
        <ul className="list-disc space-y-2 pl-5 marker:text-clay-400">
          <li>What you wrote in groups, without your name. A group you run passes to the member who joined first.</li>
          <li>If someone blocked you, we keep a coded version of your email address for up to 12 months after deletion. This keeps the block in place if you sign up again with the same address.</li>
          <li>Safety reports, for 12 months, without naming you.</li>
        </ul>
      </Part>
      <Part title="Before you go">
        <p>This cannot be undone, by you or by us. If you want a copy of your data, download it first. If you only want a break, turn off being found instead.</p>
        <div className="flex flex-wrap gap-3">
          <ButtonLink href="/settings/data" variant="secondary">Download my data</ButtonLink>
          <ButtonLink href="/settings/discoverability" variant="secondary">Stop being found</ButtonLink>
        </div>
      </Part>
      <ConfirmAction
        trigger={(open) => <Button variant="danger" onClick={open} next="You confirm on the next step. Nothing is deleted yet.">Delete my account</Button>}
        title="Delete your account for good?"
        consequence="Your agent, memories, intentions and chats are erased, and nobody can bring them back."
        typeToConfirm="DELETE"
        confirmLabel="Delete everything now"
        cancelLabel="Keep my account"
        danger
        errorMessage={errorMessage}
        onConfirm={deleteAccount}
      />
    </>
  )
}
