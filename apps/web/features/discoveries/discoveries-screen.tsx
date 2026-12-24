'use client'

import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import { Suspense, type ReactNode } from 'react'
import { Banner, Button, ButtonLink, EmptyState, ErrorState, Icon, Loading, Page, Skeleton, Tabs } from '@/components'
import { useIntentions, useMyAgent, useMyAgentQuery, type MyAgent } from '@/features/intentions/api'
import { AgentUpdates } from '@/features/world/conversations'
import { DeviceAlerts } from '@/features/notifications/device-alerts'
import { PLACES } from '@/features/world/copy'
import { useWorldConversations } from '@/features/world/use-world'
import { useMe } from '@/lib/me'
import { report } from '@/features/intentions/words'
import { useDiscoveries, type View } from './api'
import { DiscoveryList } from './discovery-card'
import { views } from './words'

const order: View[] = ['new', 'incoming', 'saved', 'history']

export function DiscoveriesScreen() {
  return <Suspense><Discoveries /></Suspense>
}

function Discoveries() {
  const asked = useSearchParams().get('view')
  return asked === 'chats' ? <Chats /> : <IntroductionList asked={asked} />
}

function Chats() {
  const agent = useMyAgentQuery()
  const me = useMe()
  const chat = useSearchParams().get('chat') || undefined
  return (
    <div className="mx-auto w-full max-w-3xl px-5 pt-2 pb-10 sm:px-8 lg:pt-8">
      <nav aria-label="Agent update links" className="mb-2 flex flex-wrap items-center justify-between gap-x-3 text-[0.9375rem] font-bold text-moss-800">
        <Link href="/discoveries" className="inline-flex min-h-11 items-center gap-1.5 hover:underline"><Icon name="back" size={18} />Discoveries</Link>
        <Link href="/settings/social" className="inline-flex min-h-11 items-center gap-1.5 hover:underline"><Icon name="settings" size={17} />Social behaviour</Link>
      </nav>
      <h1 className="display mb-5 text-[2.125rem] sm:text-[2.75rem]">Agent updates</h1>
      {agent.data ? <AgentUpdates showTranscripts key={chat} initialId={chat} agent={agent.data} places={PLACES} timezone={me.data?.timezone} /> :
        agent.isError ? <ErrorState error={agent.error} onRetry={() => void agent.refetch()} /> : <Loading label="Loading agent updates" />}
    </div>
  )
}

function AgentUpdatesLink() {
  const agent = useMyAgentQuery()
  const chats = useWorldConversations(agent.data?.id, { filter: 'pending', limit: 1 })
  const pending = !chats.isError && chats.data?.items.find((chat) => chat.match_followup || (chat.owner_question && !chat.owner_answer))
  return (
    <Link href={pending ? `/discoveries?view=chats&chat=${encodeURIComponent(pending.id)}` : '/discoveries?view=chats'} className="mb-5 flex min-h-14 items-center gap-3 rounded-2xl bg-moss-100 px-4 py-3 leading-snug text-moss-800 hover:bg-paper">
      <Icon name="chats" size={24} />
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <strong className="block">Agent updates</strong>
        <span className="text-[0.9375rem]">{pending ? `${agent.data?.name || 'Your agent'} has a question for you`
          : 'Read finished island chats and review search checks'}</span>
      </span>
      <Icon name="forward" size={18} />
    </Link>
  )
}

function IntroductionList({ asked }: { asked: string | null }) {
  const view = order.find((item) => item === asked) ?? 'new'
  const agent = useMyAgent()
  const list = useDiscoveries(view)

  return (
    <Page title="Discoveries" intro="When your agent finds a reason to introduce you, you’ll see it here. You both decide whether to connect.">
      <AgentUpdatesLink />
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
  const { items } = list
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
          <p className="mb-4 text-bark">{view === 'new' && items.every(item => item.status === 'seen')
            ? items.length === 1 ? 'You’ve opened this introduction. It’s waiting for your decision.' : 'These introductions are waiting for your decision.'
            : views[view].about}</p>
          <DiscoveryList items={items} heading="h2" />
          {list.isFetchNextPageError && <Banner tone="problem" className="mt-5">Older ones did not load. Please try again.</Banner>}
          {list.hasNextPage && <div className="mt-6 flex justify-center"><Button variant="secondary" busy={list.isFetchingNextPage} busyLabel="Loading" onClick={() => void list.fetchNextPage()}>Show older ones</Button></div>}
        </>
      ) : (
        <Empty view={view} agent={agent} />
      )}
      {view === 'new' && items.length > 0 && <SearchStatus agent={agent} />}
    </>
  )
}

function SearchStatus({ agent }: { agent: MyAgent }) {
  const { data } = useIntentions()
  const active = data?.items.filter(item => item.status === 'active') ?? []
  const first = active[0]
  if (!first) return null
  const single = active.length === 1
  return (
    <div className="mt-8 border-t-2 border-dashed border-ink/15 pt-5 text-bark">
      <p>{agent.paused ? `${agent.name} is paused.` : `${agent.name} keeps looking as you go about your day.`}</p>
      <Link className="link inline-flex min-h-11 items-center font-bold text-moss-800" href={agent.paused ? '/agent' : single ? `/intentions/${first.id}` : '/intentions'}>
        {agent.paused ? 'Go to your agent to resume' : single ? 'See your active intention' : `See your ${active.length} active intentions`}
      </Link>
    </div>
  )
}

function Empty({ view, agent }: { view: View; agent: MyAgent }) {
  const state = (title: string, text: ReactNode, action?: ReactNode) => <EmptyState spot="no-discoveries" avatar={agent.avatar} accent={agent.accent} title={title} action={action}>{text}</EmptyState>
  if (view === 'new') return <EmptyNew agent={agent} state={state} />
  if (view === 'incoming') return state('No agent has found you yet', 'When someone else’s agent thinks you would get along, it asks here first. You do not need to do anything. A clear headline and interests you allow to be shared make you easier to find.', <ButtonLink variant="secondary" href="/settings">Check what others can see</ButtonLink>)
  if (view === 'saved') return state('Nothing saved', 'When you are not ready to decide about someone, choose “Save for later” on their page and they wait here.')
  return state('Nothing settled yet', 'Introductions move here after you pass, after you both say yes, or when one is not going ahead.')
}

/** Says the real reason there is nobody new, in order of what stops the search. */
function EmptyNew({ agent, state }: { agent: MyAgent; state: (title: string, text: ReactNode, action?: ReactNode) => ReactNode }) {
  const { data } = useIntentions()
  if (!data) return state('Nobody new right now', 'When your agent has someone to show you, they appear here.')
  const active = data.items.filter(({ status }) => status === 'active')
  const first = active[0]
  if (!first) {
    const waiting = data.items.find(item => item.status === 'needs_input')
    if (waiting) return state(`${agent.name} needs your input`, 'Your search is waiting for an answer.', <ButtonLink href={`/intentions/${waiting.id}`}>Review the search</ButtonLink>)
    const paused = data.items.some(({ status }) => status === 'paused')
    return state(
      'Nobody is being looked for',
      paused ? 'Your searches are paused. Resume one to look for someone specific.' : `Tell ${agent.name} who you’d like to meet, or check Agent updates to see who your agent has met.`,
      paused ? <ButtonLink href="/intentions">See your intentions</ButtonLink> : <ButtonLink href="/intentions/new">Choose who to look for</ButtonLink>,
    )
  }
  if (agent.paused) return state(`${agent.name} is paused`, 'Nobody is being looked for until you resume it.', <ButtonLink href="/agent">Go to the Agent page</ButtonLink>)
  const progress = state(
    'Nobody new yet',
    active.length === 1 ? (
      <>
        <p>“{first.objective}”</p>
        <p className="mt-2">{report(first)}</p>
      </>
    ) : `I’m keeping your ${active.length} intentions in mind as I explore the island. I’ll let you know when I find a fit.`,
    <ButtonLink variant="secondary" href={active.length === 1 ? `/intentions/${first.id}` : '/intentions'}>See how it is going</ButtonLink>,
  )
  return <>{progress}<DeviceAlerts invitation /></>
}
