'use client'

import { Button, ConfirmAction, EmptyState, ErrorState, Loading, Skeleton, useToast } from '@/components'
import { PersonName, PersonPicture } from '@/features/connections/person'
import { errorMessage } from '@/lib/api/errors'
import { useBlocks, useUnblock } from './use-settings'

export function Blocked() {
  const blocks = useBlocks()
  const unblock = useUnblock()
  const toast = useToast()
  if (!blocks.data) return blocks.isError ? <ErrorState error={blocks.error} onRetry={() => void blocks.refetch()} /> : <Loading label="Loading the people you blocked"><Skeleton className="h-20" /></Loading>
  if (!blocks.data.length) return <EmptyState title="You have not blocked anyone">You can block someone from their introduction, your chat or a group. They are not told.</EmptyState>
  return (
    <>
      <p>These people cannot reach you, and your agents never look at each other. They have not been told.</p>
      <ul className="space-y-3">
        {blocks.data.map((person) => (
          <li key={person.id} className="flex flex-wrap items-center gap-4 rounded-lg bg-paper p-4 shadow-clay ring-1 ring-ink/10">
            <PersonPicture person={person} size={52} />
            <PersonName person={person} className="flex-1" />
            <ConfirmAction
              trigger={(open) => <Button variant="secondary" onClick={open}>Unblock<span className="sr-only"> {person.deleted_account ? 'this person' : person.first_name}</span></Button>}
              title={person.deleted_account ? 'Unblock this person?' : `Unblock ${person.first_name}?`}
              consequence={person.deleted_account ? "If this person signs up again with the same email, your agents may find each other. Your old chat stays closed." : "Your agents may find each other again and could suggest an introduction. Your old chat stays closed, and they are not told about this."}
              confirmLabel={person.deleted_account ? 'Unblock this person' : `Unblock ${person.first_name}`}
              cancelLabel="Keep blocked"
              errorMessage={errorMessage}
              onConfirm={async () => { await unblock.mutateAsync(person.id); toast({ message: person.deleted_account ? 'Block removed.' : `${person.first_name} is unblocked.` }) }}
            />
          </li>
        ))}
      </ul>
    </>
  )
}
