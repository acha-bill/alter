'use client'

import type { ReactNode } from 'react'
import { ConfirmAction, useToast } from '@/components'
import { errorMessage } from '@/lib/api/errors'
import { useEndContact } from './use-connections'

/** Ends contact without blocking. Says what stays, what stops and what the other person sees. */
export function EndContact({ connectionId, name, trigger }: { connectionId: string; name: string; trigger: (open: () => void) => ReactNode }) {
  const end = useEndContact()
  const toast = useToast()
  return (
    <ConfirmAction
      trigger={trigger}
      title={`End contact with ${name}?`}
      consequence={
        <ul className="list-disc space-y-1.5 pl-5 marker:text-clay-400">
          <li>Neither of you can write in this chat any more. You can both still read it.</li>
          <li>Plans you have not done yet are cancelled.</li>
          <li>{name} sees that the chat is closed, but not who closed it or why.</li>
          <li>You cannot reopen the chat yourself. Your agents could introduce you again one day. To rule that out, block {name} instead.</li>
        </ul>
      }
      confirmLabel="End contact"
      cancelLabel="Stay in contact"
      danger
      errorMessage={errorMessage}
      onConfirm={async () => {
        await end.mutateAsync(connectionId)
        toast({ message: `Contact with ${name} has ended.` })
      }}
    />
  )
}
