'use client'

import { useSearchParams } from 'next/navigation'
import { Suspense, useCallback, useMemo, useState } from 'react'
import { ErrorState, Loading } from '@/components'
import { useCatalog, usePersonality } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { useMe, type Me } from '@/lib/me'
import { About } from './about'
import { Arrival } from './arrival'
import { Place, Welcome, You } from './basics'
import { Check, Result } from './check'
import { FlowContext } from './flow'
import { ShellContext } from './frame'
import { FirstIntention, type Started } from './intention'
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
  const wanted = useSearchParams().get('at')
  const result = usePersonality()
  const catalog = useCatalog()
  const [placeSkipped, setPlaceSkipped] = useDraft<boolean>(`${me.id}.no-place`)
  const [started, setStarted] = useState<Started>()
  const go = useCallback((screen: ScreenId) => window.history.pushState(null, '', `/onboarding?at=${screen}`), [])
  const flow = useMemo(() => ({ me, go }), [me, go])

  const failed = [result, catalog].find((query) => query.isError && query.data === undefined)
  if (failed) return <main className="grid min-h-dvh place-content-center px-5"><h1 className="sr-only">Set up your agent</h1><ErrorState error={failed.error} onRetry={() => { void result.refetch(); void catalog.refetch() }} /></main>
  if (result.data === undefined || !catalog.data) return waiting
  if (started) return <Arrival started={started} catalog={catalog.data} />

  const screen = resolveScreen(wanted, { me, hasResult: result.data !== null, placeSkipped: Boolean(placeSkipped) })
  const before = previousScreen(screen, me.onboarding_step)
  return (
    <FlowContext value={flow}>
      <ShellContext value={{ screen, back: before ? () => go(before) : null }}>
        {screen === 'welcome' && <Welcome />}
        {screen === 'you' && <You />}
        {screen === 'place' && <Place onSkip={() => setPlaceSkipped(true)} />}
        {screen === 'check' && <Check />}
        {screen === 'result' && result.data && <Result result={result.data} />}
        {(screen === 'personality' || screen === 'look' || screen === 'name') && <Meet part={screen} catalog={catalog.data} />}
        {screen === 'about' && <About />}
        {screen === 'privacy' && <Privacy />}
        {screen === 'intention' && <FirstIntention catalog={catalog.data} onStarted={setStarted} />}
      </ShellContext>
    </FlowContext>
  )
}
