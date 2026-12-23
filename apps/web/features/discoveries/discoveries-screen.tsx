'use client'

import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import { Suspense, type ReactNode } from 'react'
import { Banner, Button, ButtonLink, EmptyState, ErrorState, Loading, Page, Skeleton, Tabs } from '@/components'
import { useIntentions, useMyAgent, type MyAgent } from '@/features/intentions/api'
import { nextLook } from '@/features/intentions/words'
import { useDiscoveries, type View } from './api'
import { DiscoveryList } from './discovery-card'
import { allowanceSentence, usedUp, views } from './words'

const order: View[] = ['new', 'incoming', 'saved', 'history']

export function DiscoveriesScreen() {
  return <Suspense><Discoveries /></Suspense>
}

function Discoveries() {
  const asked = useSearchParams().get('view')
  const view = order.find((item) => item === asked) ?? 'new'
  const agent = useMyAgent()
  const list = useDiscoveries(view)

  return (
    <Page title="Discoveries" intro="People worth meeting, and why. Nobody can write to you until you both say yes.">
      <Tabs
        label="Which discoveries to show"
        // Four equal columns on a phone, with each count under its name, so no tab wraps or hides.
        className="max-sm:[&_[role=tab]]:flex-col max-sm:[&_[role=tab]]:gap-0.5 max-sm:[&_[role=tab]]:pb-1.5 max-sm:[&_[role=tab]]:text-[0.9375rem] max-sm:[&_[role=tablist]]:grid max-sm:[&_[role=tablist]]:grid-cols-4 max-sm:[&_[role=tablist]]:gap-x-1"
        value={view}
        // Keeps the tab in the address, so Back from a person returns to it.
        onChange={(next) => window.history.replaceState(null, '', next === 'new' ? '/discoveries' : `/discoveries?view=${next}`)}
        tabs={order.map((value) => ({ value, label: views[value].label, count: list.counts?.[value], panel: value === view ? <Panel view={view} list={list} agent={agent} /> : null }))}
      />
    </Page>
  )
}

function Panel({ view, list, agent }: { view: View; list: ReturnType<typeof useDiscoveries>; agent: MyAgent }) {
  const { items, allowance } = list
  if (list.isPending) {
    return (
      <Loading label={`Loading ${views[view].label.toLowerCase()} discoveries`} className="space-y-4">
        <Skeleton className="h-48 rounded-xl" />
        <Skeleton className="h-48 rounded-xl" />
      </Loading>
    )
  }
  if (!items) return <ErrorState error={list.error} onRetry={() => void list.refetch()} />
  return (
    <>
      {list.isError && !list.isFetchNextPageError && <Banner tone="warning" className="mb-5">This list could not be refreshed, so it may be out of date.</Banner>}
      {items.length ? (
        <>
          <p className="mb-4 text-bark">{views[view].about}</p>
          <DiscoveryList items={items} heading="h2" />
          {list.isFetchNextPageError && <Banner tone="problem" className="mt-5">Older ones did not load. Please try again.</Banner>}
          {list.hasNextPage && <div className="mt-6 flex justify-center"><Button variant="secondary" busy={list.isFetchingNextPage} busyLabel="Loading" onClick={() => void list.fetchNextPage()}>Show older ones</Button></div>}
        </>
      ) : (
        <Empty view={view} agent={agent} full={allowance ? usedUp(allowance) : false} />
      )}
      {view === 'new' && allowance && (
        <div className="mt-9 border-t-2 border-dashed border-ink/15 pt-5 text-[0.9375rem] text-bark">
          <p>{allowanceSentence(allowance, agent.name)}</p>
          {usedUp(allowance) && <Link href="/billing" className="link mt-1 inline-flex min-h-11 items-center font-bold text-ink">See what Premium includes</Link>}
        </div>
      )}
    </>
  )
}

function Empty({ view, agent, full }: { view: View; agent: MyAgent; full: boolean }) {
  const state = (title: string, text: ReactNode, action?: ReactNode) => <EmptyState spot="no-discoveries" avatar={agent.avatar} accent={agent.accent} title={title} action={action}>{text}</EmptyState>
  if (view === 'new') return <EmptyNew agent={agent} full={full} state={state} />
  if (view === 'incoming') return state('No agent has found you yet', 'When someone else’s agent thinks you would get along, it asks here first. You do not need to do anything. A clear headline and interests you allow to be shared make you easier to find.', <ButtonLink variant="secondary" href="/settings">Check what others can see</ButtonLink>)
  if (view === 'saved') return state('Nothing saved', 'When you are not ready to decide about someone, choose “Save for later” on their page and they wait here.')
  return state('Nothing settled yet', 'Introductions move here after you pass, after you both say yes, or when one is not going ahead.')
}

/** Says the real reason there is nobody new, in order of what stops the search. */
function EmptyNew({ agent, full, state }: { agent: MyAgent; full: boolean; state: (title: string, text: ReactNode, action?: ReactNode) => ReactNode }) {
  const { data } = useIntentions()
  if (!data) return state('Nobody new right now', 'When your agent has someone to show you, they appear here.')
  const active = data.items.filter(({ status }) => status === 'active')
  const first = active[0]
  if (!first) {
    const paused = data.items.some(({ status }) => status === 'paused')
    return state(
      'Nobody is being looked for',
      paused ? 'Your intentions are paused. Resume one and I go out again.' : 'I do not have an intention to work on. Tell me who to look for and I bring people here.',
      paused ? <ButtonLink href="/intentions">See your intentions</ButtonLink> : <ButtonLink href="/intentions/new">Choose who to look for</ButtonLink>,
    )
  }
  if (agent.paused) return state(`${agent.name} is paused`, 'Nobody is being looked for until you resume it.', <ButtonLink href="/agent">Go to the Agent page</ButtonLink>)
  if (full) return state('That is everyone for this month', 'You have settled everyone I brought you, and your plan’s count for this month is used up. Agents can still find you.')
  const next = nextLook(first, false, new Date())
  return state(
    'Nobody new yet',
    <>
      <p>{active.length === 1 ? `I am looking for “${first.objective}”.` : `I am working on ${active.length} intentions.`} {first.progress.note ?? 'I only bring someone when there is a real reason to.'}</p>
      {next && <p className="mt-2">{next}</p>}
    </>,
    <ButtonLink variant="secondary" href={active.length === 1 ? `/intentions/${first.id}` : '/intentions'}>See how it is going</ButtonLink>,
  )
}
