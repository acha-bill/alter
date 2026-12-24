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
import { IntentCriteria } from './criteria'
import { FlowContext } from './flow'
import { ShellContext } from './frame'
import { editable } from './goal'
import { FirstIntention, type Draft, type Started } from './intention'
import { Meet } from './meet'
import { Privacy } from './privacy'
import { previousScreen, resolveScreen, type ScreenId } from './steps'

const waiting = <main className="grid min-h-dvh place-content-center px-5"><Loading label="Opening your setup" /></main>

/**
 * Setting up, from the first name to the first search. What the server has saved decides
 * how far someone may go; the address says which screen they are on, so reload and the
 * browser's Back both work.
 */
export function OnboardingScreen() {
  const { data: me } = useMe()
  return <Suspense fallback={waiting}>{me ? <Flow me={me} /> : waiting}</Suspense>
}

function Flow({ me }: { me: Me }) {
  const params = useSearchParams()
  const wanted = params.get('at')
  const fromReview = me.onboarding_step === 'intention' && params.get('from') === 'review'
  const [held, writeGoal] = useDraft<Draft>(`${me.id}.intention`)
  const recover = me.onboarding_step !== 'eligibility' && !held
  const drafts = useQuery({
    queryKey: [...keys.intentions, 'onboarding'],
    enabled: recover,
    queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })),
  })
  const saved = drafts.data?.items.find(item => item.status === 'draft')
  const goal: Draft | undefined = held ?? (saved ? { part: 'review', id: saved.id, text: saved.objective ?? '', draft: editable(saved) } : undefined)
  const catalog = useCatalog()
  const [started, setStarted] = useState<Started>()
  const go = useCallback((screen: ScreenId, editing = false) => {
    window.history.pushState(null, '', `/onboarding?at=${screen}${editing ? '&from=review' : ''}`)
  }, [])
  const flow = { me, go, goal, writeGoal }

  const failed = catalog.isError && !catalog.data ? catalog : recover && drafts.isError && !drafts.data ? drafts : null
  if (failed) return <main className="grid min-h-dvh place-content-center px-5"><h1 className="sr-only">Set up your agent</h1><ErrorState error={failed.error} onRetry={() => { void failed.refetch() }} /></main>
  if (!catalog.data) return waiting
  if (started) return <Arrival started={started} catalog={catalog.data} />

  if (recover && !drafts.data) return waiting
  const screen = resolveScreen(wanted, me.onboarding_step)
  const before = fromReview ? 'intention' : previousScreen(screen, me.onboarding_step)
  return (
    <FlowContext value={flow}>
      <ShellContext value={{ screen, back: before ? () => go(before) : null }}>
        {screen === 'you' && <You />}
        {screen === 'place' && <Place />}
        {screen === 'criteria' && <IntentCriteria fromReview={fromReview} />}
        {(screen === 'look' || screen === 'name') && <Meet part={screen} catalog={catalog.data} />}
        {screen === 'about' && <About />}
        {screen === 'privacy' && <Privacy />}
        {screen === 'intention' && <FirstIntention catalog={catalog.data} onStarted={setStarted} />}
      </ShellContext>
    </FlowContext>
  )
}
