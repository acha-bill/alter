'use client'

import Link from 'next/link'
import { useSearchParams } from 'next/navigation'
import { Suspense, type ReactNode } from 'react'
import { Banner, Button, ButtonLink, EmptyState, ErrorState, Icon, Loading, Page, Skeleton, Tabs } from '@/components'
import { useIntentions, useMyAgent, useMyAgentQuery, type MyAgent } from '@/features/intentions/api'
import { AgentChats } from '@/features/world/conversations'
import { PLACES } from '@/features/world/copy'
import { useWorldConversations } from '@/features/world/use-world'
import { useMe } from '@/lib/me'
import { moment, nextLook } from '@/features/intentions/words'
import { useDiscoveries, type View } from './api'
import { DiscoveryList } from './discovery-card'
import { allowanceSentence, usedUp, views } from './words'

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
    <Page title="Agent chats">
      <Link href="/discoveries" className="mb-3 inline-flex min-h-11 items-center gap-1 font-bold"><Icon name="back" size={20} />Discoveries</Link>
      {agent.data ? <AgentChats key={chat} initialId={chat} agent={agent.data} places={PLACES} timezone={me.data?.timezone} /> :
        agent.isError ? <ErrorState error={agent.error} onRetry={() => void agent.refetch()} /> : <Loading label="Loading agent chats" />}
    </Page>
  )
}

function AgentChatsLink() {
  const agent = useMyAgentQuery()
  const chats = useWorldConversations(agent.data?.id)
  const walks = chats.isError ? [] : chats.data?.items.filter(chat => chat.spontaneous && chat.exchange.length) ?? []
  const live = walks.some(chat => chat.status === 'talking')
  const count = walks.length
  const pending = !chats.isError && chats.data?.items.find((chat) => chat.owner_question && !chat.owner_answer)
  return (
    <Link href={pending ? `/discoveries?view=chats&chat=${encodeURIComponent(pending.id)}` : '/discoveries?view=chats'} className="mb-5 flex min-h-14 items-center gap-3 rounded-2xl bg-moss-100 px-4 py-3 leading-snug text-moss-800 hover:bg-paper">
      <Icon name="chats" size={24} />
      <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        <strong className="block">Agent chats</strong>
        <span className="text-[0.9375rem]">{pending ? `${agent.data?.name || 'Your agent'} has a question for you` : live ? `${agent.data?.name || 'Your agent'} is talking now`
          : count ? `${count} recent island ${count === 1 ? 'chat' : 'chats'} · Read conversations` : 'Follow live conversations and read past ones'}</span>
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
      <AgentChatsLink />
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
          <p className="mb-4 text-bark">{view === 'new' && items.every(item => item.status === 'seen')
            ? items.length === 1 ? 'You’ve opened this introduction. It’s waiting for your decision.' : 'These introductions are waiting for your decision.'
            : views[view].about}</p>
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
          {items.length > 0 && !usedUp(allowance) && !agent.paused && <NextSearch agent={agent} />}
          {usedUp(allowance) && <Link href="/billing" className="link mt-1 inline-flex min-h-11 items-center font-bold text-ink">See what Premium includes</Link>}
        </div>
      )}
    </>
  )
}

function NextSearch({ agent }: { agent: MyAgent }) {
  const { data } = useIntentions()
  const { data: me } = useMe()
  const now = new Date()
  const check = data?.items.filter(i => i.status === 'active' && i.next_explore_at && new Date(i.next_explore_at) > now)
    .sort((a, b) => Date.parse(a.next_explore_at!) - Date.parse(b.next_explore_at!))[0]
  if (!check?.next_explore_at) return null
  return (
    <Link className="mt-2 inline-flex min-h-11 items-center gap-1 font-bold text-moss-800 underline" href={`/intentions/${check.id}`}>
      {agent.name}’s next scheduled search is {moment(check.next_explore_at, now, me?.timezone)}.
    </Link>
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
    const waiting = data.items.find(item => item.status === 'needs_input')
    if (waiting) return state(`${agent.name} needs your input`, 'Your search is waiting for an answer.', <ButtonLink href={`/intentions/${waiting.id}`}>Review the search</ButtonLink>)
    const paused = data.items.some(({ status }) => status === 'paused')
    return state(
      'Nobody is being looked for',
      paused ? 'Your searches are paused. Resume one to look for someone specific.' : `Tell ${agent.name} who you’d like to meet, or look in Agent chats to see who you’ve crossed paths with.`,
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
