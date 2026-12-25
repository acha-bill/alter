'use client'

import { useMutation } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { useEffect, useState } from 'react'
import { Button, ButtonLink, ErrorState, useToast } from '@/components'
import { useDraft } from '@/features/agent/draft'
import { useMyAgent } from '@/features/intentions/api'
import { PageLoading, Problem, Subpage } from '@/features/intentions/parts'
import { GoalSetup } from '@/features/onboarding/criteria'
import type { Draft } from '@/features/onboarding/intention'
import { errorMessage } from '@/lib/api/errors'
import { useMe, type Me } from '@/lib/me'
import { useDropInvite, useInvite, usePrepare, useSendInvite, type Invite } from './api'
import { OwnerGoal } from './owner'
import { answers, startingGoal } from './starting-goal'

/** A member who said yes to a link: their matching goal goes straight there, or they set one up. */
export function InviteScreen() {
  const router = useRouter()
  const me = useMe()
  const { data, error, isPending, refetch } = useInvite()
  const drop = useDropInvite()
  // Acting on the invitation takes it away, so this page is left before it can say there is none.
  const [leaving, setLeaving] = useState(false)
  const leave = async (next: string, before: () => Promise<unknown> = () => drop.mutateAsync()) => {
    setLeaving(true)
    try {
      await before()
      router.replace(next)
    } catch (problem) {
      setLeaving(false)
      throw problem
    }
  }
  // The link's own page explains why there is nothing to set up. A draft made earlier carries on where it was.
  const to = data?.missed && !data.invite ? `/meet/${data.missed.code}`
    : data?.invite?.intention_id && data.invite.state !== 'ended' ? `/intentions/${data.invite.intention_id}` : null
  useEffect(() => {
    if (to && !leaving) router.replace(to)
  }, [to, leaving, router])

  if (error && !data) return <Subpage back="/world" backLabel="World"><ErrorState error={error} onRetry={() => void refetch()} /></Subpage>
  if (isPending || !me.data || to || (leaving && !data.invite)) return <Subpage back="/world" backLabel="World"><PageLoading label="Opening this goal" /></Subpage>
  const { invite } = data
  if (!invite) return (
    <Subpage back="/world" backLabel="World" title="Nothing waiting here">
      <p>There’s no shared goal waiting for you. Open the link again if you still want to send your agent.</p>
      <div className="mt-6"><ButtonLink href="/intentions" variant="secondary">See all your goals</ButtonLink></div>
    </Subpage>
  )
  if (invite.state === 'ended') return (
    <Subpage back="/world" backLabel="World" title={`${invite.first_name} has stopped looking for this`}>
      <p>There’s nobody to talk to there any more. You can still send your agent to look for someone.</p>
      {drop.error && <div className="mt-5"><Problem>{errorMessage(drop.error)}</Problem></div>}
      <div className="mt-6"><Button busy={leaving} onClick={() => void leave('/intentions/new').catch(() => {})}>Set up my own goal</Button></div>
    </Subpage>
  )
  return invite.matching ? <Matching invite={invite} matching={invite.matching} leave={leave} /> : <NewGoal key={invite.code} me={me.data} invite={invite} leave={leave} />
}

type Leave = (next: string, before?: () => Promise<unknown>) => Promise<void>

function Matching({ invite, matching, leave }: { invite: Invite; matching: NonNullable<Invite['matching']>; leave: Leave }) {
  const toast = useToast()
  const agent = useMyAgent()
  const send = useSendInvite()
  const decline = useMutation({ mutationFn: () => leave(goal) })
  const name = invite.first_name
  const goal = `/intentions/${matching.id}`
  const failed = send.error ?? decline.error
  return (
    <Subpage back="/world" backLabel="World" title="You already have a goal for this">
      <OwnerGoal page={invite} />
      <p className="mt-5">You’re looking for the same kind of thing: <strong>{matching.objective}</strong>. {agent.name} can take that goal to {name}’s agent, with the match questions you already set.</p>
      {failed && <div className="mt-5"><Problem>{errorMessage(failed)}</Problem></div>}
      <div className="mt-7 space-y-5">
        <Button size="lg" block busy={send.isPending} busyLabel={`Sending ${agent.name}`} disabled={decline.isPending}
          next={`If you’re a good fit, you and ${name} both get an introduction.`}
          onClick={() => void leave(goal, () => send.mutateAsync({ id: matching.id })).then(() => toast({ message: `${agent.name} is on the way to ${name}’s agent.` }), () => {})}>Send {agent.name} to {name}’s agent</Button>
        <Button block variant="secondary" busy={decline.isPending} disabled={send.isPending} next={`Your goal keeps running as it is. ${name} isn’t told.`}
          onClick={() => decline.mutate()}>Don’t contact {name}’s agent</Button>
      </div>
    </Subpage>
  )
}

function NewGoal({ me, invite, leave }: { me: Me; invite: Invite; leave: Leave }) {
  const router = useRouter()
  const prepare = usePrepare()
  const key = `${me.id}.invite.${invite.code}`
  const [goal, setGoal] = useDraft<Draft>(key)
  return (
    <GoalSetup mode="new" invite={invite} state={goal ?? startingGoal(invite)} update={setGoal} revisionKey={`${key}.edit`}
      onBack={() => router.push('/world')}
      onOther={async () => {
        await leave('/intentions/new')
        setGoal(null)
      }}
      onSaved={async saved => {
        // Compatibility comes next, then the plan with the button that sends the agent.
        await leave(`/intentions/new?draft=${saved.id}`, answers(invite, saved.draft?.category) ? () => prepare(saved.id!) : undefined)
        setGoal(null)
      }} />
  )
}
