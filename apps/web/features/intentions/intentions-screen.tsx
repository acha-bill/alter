'use client'

import Link from 'next/link'
import { Banner, ButtonLink, cx, EmptyState, ErrorState, Icon, Loading, Page, Skeleton, StatusPill, Tally } from '@/components'
import { useIntentions, useMyAgent, type Allowance, type Intention, type MyAgent } from './api'
import { PlaceWindow, Section, useCategory } from './parts'
import { isOver, remark, statusWords, tally } from './words'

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
      title="Goals"
      intro={`Each goal is one kind of person ${agent.name === 'Your agent' ? 'your agent' : agent.name} looks for and checks on your behalf.`}
      action={open && <ButtonLink href="/intentions/new" icon="plus">New goal</ButtonLink>}
    >
      {intentions.isPending ? (
        <Loading label="Loading your goals" className="space-y-5">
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
              Nobody is being looked for or contacted, on any goal.
            </Banner>
          )}
          {!open && (
            <EmptyState
              avatar={agent.avatar}
              accent={agent.accent}
              title={over.length ? 'Nothing is running' : 'I do not know who to look for yet'}
              action={<ButtonLink size="lg" href="/intentions/new" next="You choose what it is for. Nobody is contacted until you say so.">Tell {agent.name === 'Your agent' ? 'your agent' : agent.name} who to look for</ButtonLink>}
            >
              {over.length ? 'Your previous goals have ended. Tell me who you’d like to meet next.' : 'A new friend, a mentor, someone to practise French with. Tell me in a sentence and I will ask about the rest.'}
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
  return <>{limit === 1 ? 'Your plan runs one goal at a time' : `${used} of ${limit} goals running`}</>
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
  const { status, progress } = intention
  const count = intention.match_questions?.length ?? 0
  const live = status === 'active' && !agent.paused
  const numbers = status === 'draft' ? [] : tally([intention])
  const said = remark(intention, agent.paused)
  return (
    <li className={cx('relative rounded-xl p-5 ring-1 ring-ink/8 sm:p-6', live || status === 'needs_input' ? 'bg-paper shadow-lift' : 'bg-paper/70 shadow-clay')}>
      <div className="flex items-start gap-4">
        <PlaceWindow district={category?.district} size={60} className={cx(!live && status !== 'needs_input' && 'opacity-70 saturate-50')} />
        <div className="min-w-0 flex-1">
          {/* The heading above says every other state. */}
          {live && <StatusPill tone="live" className="mb-1.5">{progress.investigating ? 'Checking the fit' : 'Out looking'}</StatusPill>}
          <h3 className="display text-[1.5rem] sm:text-[1.75rem]">{intention.objective}</h3>
          <p className="mt-1 text-[0.9375rem] text-bark">{[category?.label ?? 'Goal', count > 0 && `${count} match ${count === 1 ? 'question' : 'questions'} of yours`].filter(Boolean).join(' · ')}</p>
        </div>
      </div>
      {numbers.length > 0 && <Tally items={numbers} className="mt-4" />}
      {said && <p className="mt-4 leading-snug"><strong className="text-clay-700">{agent.name}:</strong> {said}</p>}
      <div className="mt-3 flex flex-wrap items-center justify-between gap-x-4">
        <Link href={`/intentions/${intention.id}`} className="inline-flex min-h-12 items-center gap-2 font-bold after:absolute after:inset-0 after:rounded-xl hover:underline">
          {actions[status] ?? 'See progress, change or pause'}
          <span className="sr-only">: {intention.objective}</span>
          <Icon name="forward" size={20} />
        </Link>
        {live && progress.discoveries > 0 && <Link href="/discoveries" className="link relative z-10 inline-flex min-h-12 items-center font-bold text-moss-800">See who I found</Link>}
      </div>
    </li>
  )
}
