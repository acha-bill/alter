'use client'

import Link from 'next/link'
import { Banner, ButtonLink, cx, EmptyState, ErrorState, Icon, Loading, Page, Skeleton } from '@/components'
import { useIntentions, useMyAgent, type Allowance, type Intention, type MyAgent } from './api'
import { AgentSays, PlaceWindow, Section, useCategory } from './parts'
import { useVoice } from './approach-editor'
import { isOver, report, statusWords } from './words'

export function IntentionsScreen() {
  const intentions = useIntentions()
  const agent = useMyAgent()
  const items = intentions.data?.items ?? []
  const of = (...statuses: Intention['status'][]) => items.filter(({ status }) => statuses.includes(status))
  const waiting = of('needs_input')
  const active = of('active')
  const drafts = of('draft')
  const paused = of('paused')
  const over = items.filter(isOver)
  const open = items.length > over.length

  return (
    <Page
      title="Intentions"
      intro={`An intention tells ${agent.name === 'Your agent' ? 'your agent' : agent.name} who to look for. Set a personality and private match questions for each search.`}
      action={open && <ButtonLink href="/intentions/new" icon="plus">New intention</ButtonLink>}
    >
      {intentions.isPending ? (
        <Loading label="Loading your intentions" className="space-y-5">
          <Skeleton className="h-52 rounded-xl" />
          <Skeleton className="h-28 rounded-xl" />
        </Loading>
      ) : !intentions.data ? (
        <ErrorState error={intentions.error} onRetry={() => void intentions.refetch()} />
      ) : (
        <>
          {intentions.isError && <Banner tone="warning" className="mb-5">This list could not be refreshed, so it may be out of date.</Banner>}
          {agent.paused && open && (
            <Banner tone="warning" title={`${agent.name} is paused`} className="mb-5" action={<Link href="/agent" className="link font-bold">Go to {agent.name === 'Your agent' ? 'your agent' : agent.name} to resume</Link>}>
              Nobody is being looked for or contacted, on any intention.
            </Banner>
          )}
          {!open && (
            <EmptyState
              avatar={agent.avatar}
              accent={agent.accent}
              title={over.length ? 'Nothing is running' : 'I do not know who to look for yet'}
              action={<ButtonLink size="lg" href="/intentions/new" next="You choose what it is for. Nobody is contacted until you say so.">Tell {agent.name === 'Your agent' ? 'your agent' : agent.name} who to look for</ButtonLink>}
            >
              {over.length ? 'Your previous intentions have ended. Tell me who you’d like to meet next.' : 'A new friend, a mentor, someone to practise French with. Tell me in a sentence and I will ask about the rest.'}
            </EmptyState>
          )}
          {waiting.length > 0 && <Group title="Needs your answer" items={waiting} agent={agent} />}
          {active.length > 0 && <Group title={agent.paused ? 'On hold while your agent is paused' : 'Looking now'} items={active} agent={agent} note={<Capacity capacity={intentions.data.capacity} />} />}
          {drafts.length > 0 && <Group title="Not sent out yet" items={drafts} agent={agent} />}
          {paused.length > 0 && <Group title="Paused" items={paused} agent={agent} />}
          {over.length > 0 && (
            <Section title="Finished">
              <ul className="divide-y-2 divide-dashed divide-ink/12">
                {over.map((item) => (
                  <li key={item.id}>
                    <Link href={`/intentions/${item.id}`} className="group flex min-h-16 items-center gap-4 py-3">
                      <span className="min-w-0 flex-1">
                        <span className="block font-bold group-hover:underline">{item.objective}</span>
                        <span className="block text-[0.9375rem] text-bark">
                          {statusWords[item.status]}. {item.progress.discoveries ? `${item.progress.discoveries} ${item.progress.discoveries === 1 ? 'person' : 'people'} found.` : 'Nobody found.'}
                        </span>
                      </span>
                      <Icon name="forward" size={20} className="shrink-0 text-bark" />
                    </Link>
                  </li>
                ))}
              </ul>
            </Section>
          )}
        </>
      )}
    </Page>
  )
}

function Capacity({ capacity: { used, limit } }: { capacity: Allowance }) {
  if (limit === null) return <>{used} running</>
  return <>{used} of {limit} {limit === 1 ? 'place' : 'places'} in use</>
}

function Group({ title, note, items, agent }: { title: string; note?: React.ReactNode; items: Intention[]; agent: MyAgent }) {
  return (
    <Section title={title} className="first:mt-0" action={note && <p className="text-[0.9375rem] text-bark">{note}</p>}>
      <ul className="space-y-5">{items.map((item) => <Card key={item.id} intention={item} agent={agent} />)}</ul>
    </Section>
  )
}

const actions: Partial<Record<Intention['status'], string>> = {
  draft: 'Check it and send me out',
  needs_input: 'Read the question and answer',
  paused: 'Open to resume or change it',
}

function Card({ intention, agent }: { intention: Intention; agent: MyAgent }) {
  const category = useCategory(intention.category)
  const voice = useVoice(intention)
  const count = intention.match_questions?.length ?? 0
  const live = intention.status === 'active' && !agent.paused
  return (
    <li className={cx('relative rounded-xl p-5 ring-1 ring-ink/8 sm:p-6', live || intention.status === 'needs_input' ? 'bg-paper shadow-lift' : 'bg-paper/70 shadow-clay')}>
      <div className="flex items-start gap-4">
        <PlaceWindow district={category?.district} size={60} className={cx((intention.status === 'draft' || intention.status === 'paused' || agent.paused) && 'opacity-70 saturate-50')} />
        <div className="min-w-0 flex-1">
          <p className="text-[0.9375rem] text-bark">{category?.label ?? 'Intention'}</p>
          <h3 className="display text-[1.5rem] sm:text-[1.75rem]">{intention.objective}</h3>
          <p className="mt-2 flex flex-wrap items-center gap-2 text-sm font-bold text-moss-800">
            {voice && <span className="rounded-full bg-moss-100 px-3 py-1">{voice.name}</span>}
            {count > 0 && <span>{count} match {count === 1 ? 'question' : 'questions'}</span>}
            {intention.priority === 3 && <span className="text-clay-700">High priority</span>}
          </p>
        </div>
      </div>
      <AgentSays agent={agent} className="mt-5 [&_div]:shadow-none [&_div_div]:bg-moss-50 [&_div_div>span]:bg-moss-50">
        {report(intention, agent.paused)}
      </AgentSays>
      <div className="mt-4 flex justify-end">
        <Link href={`/intentions/${intention.id}`} className="inline-flex min-h-12 items-center gap-2 rounded-full px-3 font-bold after:absolute after:inset-0 after:rounded-xl hover:underline">
          {actions[intention.status] ?? 'See details, change or pause it'}
          <span className="sr-only">: {intention.objective}</span>
          <Icon name="forward" size={20} />
        </Link>
      </div>
    </li>
  )
}
