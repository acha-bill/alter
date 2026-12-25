'use client'

import { useSearchParams } from 'next/navigation'
import { Suspense, useCallback, useState } from 'react'
import { ErrorState, Loading } from '@/components'
import { useCatalog } from '@/features/agent/data'
import { useMe, type Me } from '@/lib/me'
import { About } from './about'
import { Arrival } from './arrival'
import { Place, You } from './basics'
import { useQuery } from '@tanstack/react-query'
import { useDraft } from '@/features/agent/draft'
import { api, call } from '@/lib/api/client'
import { keys } from '@/lib/api/keys'
import { useInvite } from '@/features/links/api'
import { Compatibility } from './compatibility'
import { WhoToMeet } from './criteria'
import { FlowContext } from './flow'
import { ShellContext } from './frame'
import { editable } from './goal'
import { FirstIntention, type Draft, type Started } from './intention'
import { Meet } from './meet'
import { Privacy } from './privacy'
import { previousScreen, resolveScreen, type ScreenId } from './steps'

const waiting = <main className="grid min-h-dvh place-content-center px-5"><Loading label="Opening your setup" /></main>

/**
 * Setting up in four screens: a name, who to meet, what makes a good match, and the plan to approve.
 * What the server has saved decides how far someone may go; the address says which screen they are on, so reload and the
 * browser's Back both work.
 */
export function OnboardingScreen() {
  const { data: me } = useMe()
  return <Suspense fallback={waiting}>{me ? <Flow me={me} /> : waiting}</Suspense>
}

function Flow({ me }: { me: Me }) {
  const params = useSearchParams()
  const wanted = params.get('at')
  const [held, writeGoal] = useDraft<Draft>(`${me.id}.intention`)
  const recover = me.onboarding_step !== 'eligibility' && me.onboarding_step !== 'about' && !held
  const drafts = useQuery({
    queryKey: [...keys.intentions, 'onboarding'],
    enabled: recover,
    queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })),
  })
  const saved = drafts.data?.items.find(item => item.status === 'draft')
  const goal: Draft | undefined = held ?? (saved ? { part: 'review', id: saved.id, text: saved.objective ?? '', draft: editable(saved), district: saved.district } : undefined)
  const catalog = useCatalog()
  const [started, setStarted] = useState<Started>()
  const go = useCallback((screen: ScreenId) => window.history.pushState(null, '', `/onboarding?at=${screen}`), [])
  // A yes to somebody's link was given before there was an account. It decides what the first goal starts from.
  const asked = useInvite(!started)
  const invited = asked.data?.invite
  const over = invited?.state === 'ended'
  const flow = { me, go, goal, writeGoal, invite: over ? null : invited, ended: over ? invited.first_name : asked.data?.missed?.name }

  const failed = catalog.isError && !catalog.data ? catalog : recover && drafts.isError && !drafts.data ? drafts : !started && asked.isError && !asked.data ? asked : null
  if (failed) return <main className="grid min-h-dvh place-content-center px-5"><h1 className="sr-only">Set up your agent</h1><ErrorState error={failed.error} onRetry={() => { void failed.refetch() }} /></main>
  if (!catalog.data) return waiting
  if (started) return <Arrival started={started} catalog={catalog.data} />

  if ((recover && !drafts.data) || !asked.data) return waiting
  const allowed = resolveScreen(wanted, me.onboarding_step)
  // There is nothing to compare before there is a goal.
  const screen = allowed === 'match' && !(goal?.draft?.category && goal.draft.objective) ? 'criteria' : allowed
  const before = previousScreen(screen)
  return (
    <FlowContext value={flow}>
      <ShellContext value={{ screen, back: before ? () => go(before) : null }}>
        {screen === 'you' && <You />}
        {screen === 'place' && <Place />}
        {screen === 'criteria' && <WhoToMeet />}
        {screen === 'match' && <Compatibility catalog={catalog.data} />}
        {screen === 'look' && <Meet catalog={catalog.data} />}
        {screen === 'about' && <About />}
        {screen === 'privacy' && <Privacy />}
        {screen === 'intention' && <FirstIntention catalog={catalog.data} onStarted={setStarted} />}
      </ShellContext>
    </FlowContext>
  )
}
