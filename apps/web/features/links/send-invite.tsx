'use client'

import { useRouter } from 'next/navigation'
import { useState } from 'react'
import { Button, ChoiceGroup, ErrorState, Loading, Skeleton, useToast } from '@/components'
import type { MyAgent } from '@/features/intentions/api'
import { Problem } from '@/features/intentions/parts'
import { errorMessage } from '@/lib/api/errors'
import { useDropInvite, useInvite, useSendInvite } from './api'

/** The last step of a goal made for somebody's link. Nothing is sent, and nothing pauses, before this. */
export function SendInvite({ id, name, agent, disabled }: { id: string; name: string; agent: MyAgent; disabled: boolean }) {
  const router = useRouter()
  const toast = useToast()
  const saved = useInvite()
  const send = useSendInvite()
  const drop = useDropInvite()
  const [picked, setPicked] = useState<string>()
  if (saved.isError && !saved.data) return <ErrorState className="py-4" error={saved.error} onRetry={() => void saved.refetch()} />
  if (!saved.data) return <Loading label="Checking your goals"><Skeleton className="h-15 rounded-full" /></Loading>

  const running = saved.data.invite?.running ?? []
  const paused = running.length === 1 ? running[0] : running.find(goal => goal.id === picked)
  const busy = send.isPending || drop.isPending
  const failed = send.error ?? drop.error
  // The page turns into the running goal at once, so this must not depend on staying on screen.
  const start = () => void send.mutateAsync({ id, pause: running.length && paused ? [paused.id] : [] })
    .then(() => toast({ message: `${agent.name} is on the way to ${name}’s agent.` }), () => {})
  return (
    <>
      {running.length === 1 && <p>You can run one goal at a time on your plan. Sending {agent.name} to {name}’s agent pauses <strong>{running[0]!.objective}</strong> until you switch back.</p>}
      {running.length > 1 && <ChoiceGroup legend="Your plan is full. Which goal should pause?" hint="It stops looking until you resume it." value={picked ?? null} onChange={setPicked}
        options={running.map(goal => ({ value: goal.id, label: goal.objective }))} />}
      {failed && <Problem>{errorMessage(failed)}</Problem>}
      <Button size="lg" block busy={send.isPending} busyLabel={`Sending ${agent.name}`} disabled={disabled || drop.isPending || (running.length > 1 && !paused)} onClick={start}
        next={agent.paused ? `${agent.name} is paused, so this waits until you resume it on the Agent page.` : `If you’re a good fit, you and ${name} both get an introduction. After that, ${agent.name} looks for other people too.`}>
        {running.length ? `Pause it and send ${agent.name}` : `Send ${agent.name} to ${name}’s agent`}
      </Button>
      {running.length > 0
        ? <Button block variant="secondary" disabled={busy} next={`This stays a draft. ${name}’s agent isn’t contacted.`} onClick={() => router.push('/intentions')}>{running.length === 1 ? 'Keep it running' : 'Keep them all running'}</Button>
        : <Button block variant="quiet" busy={drop.isPending} disabled={send.isPending} onClick={() => drop.mutate()}>Don’t contact {name}’s agent</Button>}
    </>
  )
}
