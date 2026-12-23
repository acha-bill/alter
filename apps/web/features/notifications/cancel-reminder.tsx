'use client'

import type { ReactNode } from 'react'
import { ConfirmAction, useToast } from '@/components'
import { useNow } from '@/features/plans/use-now'
import { whenLabel } from '@/features/plans/when'
import { errorMessage } from '@/lib/api/errors'
import type { Reminder } from './reminder'
import { useCancelReminder } from './use-reminders'

export function CancelReminder({ reminder, trigger }: { reminder: Reminder; trigger: (open: () => void) => ReactNode }) {
  const cancel = useCancelReminder()
  const toast = useToast()
  const now = useNow()
  return (
    <ConfirmAction
      trigger={trigger}
      title="Cancel this reminder?"
      consequence={<p className="[overflow-wrap:anywhere]">“{reminder.body}”, {whenLabel(new Date(reminder.due_at), now)}. It is deleted and will not arrive. Nobody else is told.</p>}
      confirmLabel="Cancel reminder"
      cancelLabel="Keep reminder"
      danger
      errorMessage={errorMessage}
      onConfirm={async () => {
        await cancel.mutateAsync(reminder.id)
        toast({ message: 'Reminder cancelled. It will not arrive.' })
      }}
    />
  )
}
