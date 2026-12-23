'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Button, ButtonLink, Dialog } from '@/components'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { changeIntention, useIntentions, type Change, type MyAgent } from './api'
import { Problem } from './parts'

/**
 * The plan's active searches are all in use. Offers to pause one, to look at Premium, or
 * to leave things as they are, and says what each does.
 */
export function CapacityReached({ id, action, agent, message, limit: known, onClose }: { id: string; action: Extract<Change, 'activate' | 'resume'>; agent: MyAgent; message: string; limit?: number | null; onClose: () => void }) {
  const queries = useQueryClient()
  const { data } = useIntentions()
  const { data: me } = useMe()
  const running = data?.items.filter((item) => item.id !== id && (item.status === 'active' || item.status === 'needs_input')) ?? []
  // The refusal carries the limit, so the title is right at once.
  const limit = known ?? data?.capacity.limit

  const swap = useMutation({
    mutationFn: async (other: { id: string; objective: string }) => {
      await changeIntention(other.id, 'pause')
      try {
        return await changeIntention(id, action)
      } catch (error) {
        throw new Error(`“${other.objective}” is paused, but this one did not start. ${errorMessage(error)}`)
      }
    },
    onSuccess: (intention) => {
      queries.setQueryData([...keys.intentions, id], intention)
      onClose()
    },
    onSettled: () => queries.invalidateQueries({ queryKey: keys.intentions }),
  })

  return (
    <Dialog open onClose={onClose} title={limit ? `${agent.name} can look for ${limit === 1 ? 'one thing' : `${limit} things`} at a time` : `${agent.name} is already busy`}>
      <p>{message}</p>
      {swap.isError && <div className="mt-4"><Problem>{isApiError(swap.error) ? errorMessage(swap.error) : swap.error.message}</Problem></div>}
      {running.length > 0 && (
        <section className="mt-6">
          <h3 className="font-bold">Swap it with something running now</h3>
          <ul className="mt-3 space-y-3">
            {running.map((item) => (
              <li key={item.id} className="rounded-lg bg-paper p-4 shadow-clay ring-1 ring-ink/10">
                <p className="font-bold">{item.objective}</p>
                <Button
                  className="mt-3"
                  variant="secondary"
                  busy={swap.isPending && swap.variables.id === item.id}
                  busyLabel="Swapping"
                  disabled={swap.isPending && swap.variables.id !== item.id}
                  onClick={() => swap.mutate({ id: item.id, objective: item.objective })}
                  next="It stops looking until you resume it. This one starts now."
                >
                  Pause it and start this one<span className="sr-only">. This pauses “{item.objective}”</span>
                </Button>
              </li>
            ))}
          </ul>
        </section>
      )}
      <div className="mt-6 space-y-4 border-t-2 border-dashed border-ink/15 pt-5">
        <Button block variant="secondary" onClick={onClose} next="Nothing changes. You can start it later.">Keep it for later</Button>
        {me?.plan !== 'premium' && (
          <ButtonLink block variant="quiet" href="/billing" next="Shows what it includes and costs. You are not charged by looking.">See what Premium includes</ButtonLink>
        )}
      </div>
    </Dialog>
  )
}
