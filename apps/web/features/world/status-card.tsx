'use client'

import Link from 'next/link'
import type { ReactNode } from 'react'
import { Avatar, Button, ButtonLink, ConfirmAction, cx, FitMeter, Icon, StatusPill, Tally, TestMemberBadge } from '@/components'
import { useWaiting, type Summary } from '@/features/discoveries/api'
import { tally } from '@/features/intentions/words'
import { errorMessage } from '@/lib/api/errors'
import type { Schemas } from '@/lib/api/client'
import { useMe } from '@/lib/me'
import { companions, type World, type WorldEvent } from '@/world'
import { activityTitle, isOut, isStrolling, PLACES, when } from './copy'
import { usePause, useResume } from './use-world'

type Goal = Schemas['Intention']
type Props = {
  world: World
  goals: readonly Goal[]
  /** The latest moments, newest first. */
  recent: readonly WorldEvent[]
  timezone?: string
  nothingToDo: boolean
  open: boolean
  onToggle: () => void
  onDetails: () => void
  onWords: () => void
}

/** The part of the card that is always there. Closed, it is all there is: a small floating button that leaves the map free. */
export function CardHead({ agent, open, onToggle, children }: { agent: World['agent']; open: boolean; onToggle: () => void; children: ReactNode }) {
  return (
    <button type="button" aria-expanded={open} onClick={onToggle} className={cx('flex items-center text-left', open ? '-m-1.5 gap-3 w-[calc(100%+0.75rem)] rounded-lg p-1.5 hover:bg-oat/50' : 'min-h-14 max-w-full gap-2.5 rounded-[1.75rem] py-1.5 pr-2.5 pl-1.5 hover:bg-white')}>
      <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={open ? 52 : 44} />
      <span className="min-w-0 flex-1 leading-snug [overflow-wrap:anywhere]">{children}</span>
      <span className="grid size-8 shrink-0 place-items-center rounded-full bg-oat">
        <Icon name="up" size={18} strokeWidth={2.6} className={cx('transition-transform duration-200', open && 'rotate-180')} />
        <span className="sr-only">{open ? 'Hide details' : 'Show details'}</span>
      </span>
    </button>
  )
}

/** Two or three words for what the agent is doing, so the state is clear before the sentence is read. */
function pill(world: World, open: boolean): { tone: 'live' | 'found' | 'waiting' | 'rest'; words: string } {
  const { activity } = world
  const place = PLACES.find(({ id }) => id === activity.district)
  // Closed, the map already shows where. The button stays small.
  const at = open && place && isOut(world) ? ` · ${place.name}` : ''
  switch (activity.state) {
    case 'paused': return { tone: 'rest', words: 'Paused' }
    case 'waiting': return { tone: 'waiting', words: `Waiting for an answer${at}` }
    case 'investigating': return { tone: 'live', words: `${activity.encounter_id ? 'In a chat' : 'Checking the fit'}${at}` }
    case 'exploring': return { tone: 'live', words: `${isStrolling(world) ? 'Out for a walk' : 'Looking for you'}${at}` }
    case 'returning': return { tone: 'live', words: `On the way home${at}` }
    default: return activity.has_discovery ? { tone: 'found', words: 'Back with news' } : { tone: 'rest', words: 'At home' }
  }
}

/** What the agent is doing, what it has established, and the one thing the member can do next. */
export function StatusCard({ world, goals, recent, timezone, nothingToDo, open, onToggle, onDetails, onWords }: Props) {
  const { agent, activity } = world
  const { name } = agent
  const { data: me } = useMe()
  const { people: waiting, more } = useWaiting()
  const pause = usePause()
  const resume = useResume()
  const out = isOut(world)
  const paused = activity.state === 'paused'
  const { tone, words } = pill(world, open)
  const title = nothingToDo ? `Who should ${name} look for?` : activity.has_discovery ? activity.text : activityTitle(world)
  const progress = tally(goals.filter(({ status }) => status === 'active'))
  const checks = activity.checks ?? []
  const asked = me?.unread.approvals ?? 0
  const best = waiting[0]
  const fit = 'min-w-0 [overflow-wrap:anywhere] max-[359px]:px-2.5 max-[359px]:text-[0.9375rem]'

  const details = (variant: 'primary' | 'secondary') => <Button variant={variant} className={fit} onClick={onDetails}>{out && !isStrolling(world) ? 'See progress' : `What ${name} did`}</Button>
  let actions: ReactNode
  if (paused) actions = <Button block busy={resume.isPending} busyLabel={`Waking ${name}`} onClick={() => resume.mutate()}>Send {name} out again</Button>
  else if (asked) actions = <><ButtonLink className={fit} href="/agent?tab=requests">Answer {name}</ButtonLink>{details('secondary')}</>
  else if (best) actions = <><ButtonLink className={fit} href={`/discoveries/${best.id}`}>Review {best.person.first_name}</ButtonLink>{details('secondary')}</>
  else if (nothingToDo) actions = <ButtonLink href="/intentions/new" block>Tell {name} who to find</ButtonLink>
  else actions = details('primary')

  // Out and nobody found yet: the member may know where to look. One link is enough.
  const running = goals.filter(({ status }) => status === 'active')
  const spread = !paused && !asked && !best && running.length > 0 && running.every(goal => !goal.shared && !goal.progress.discoveries)

  // Closed, one line says what matters most. A name would need its test label, so people are only counted.
  const count = waiting.length
  const news = paused ? `Send ${name} out again`
    : nothingToDo ? `Tell ${name} who to find`
    : asked ? `${name} needs your OK`
    : count ? `${more ? `More than ${count} people are` : count === 1 ? '1 person is' : `${count} people are`} waiting for you`
    : ''
  const testMember = companions(activity).some((look) => look.test_member)

  return (
    <>
      <CardHead agent={agent} open={open} onToggle={onToggle}>
        <StatusPill tone={tone}>{words}</StatusPill>
        {open && <span className="mt-0.5 block font-bold">{title}</span>}
        {open && testMember && <TestMemberBadge className="mt-1" />}
        {!open && news && <span className={cx('mt-0.5 block px-1 text-[0.9375rem] font-bold', !paused && 'text-clay-700')}>{news}</span>}
      </CardHead>
      {open && (
        <div className="animate-rise [animation-duration:.25s]">
          {asked > 0 && !paused ? (
            <p className="mt-3 rounded-lg bg-ochre-100 px-3.5 py-2.5 leading-snug text-[#573a05]"><strong>{name} needs your OK.</strong> {asked === 1 ? 'Another agent asked something only you can allow.' : `Other agents asked ${asked} things only you can allow.`}</p>
          ) : best ? (
            <Waiting best={best} others={waiting.length - 1} more={more} />
          ) : checks.length > 0 && activity.state !== 'home' ? (
            <FitMeter checks={checks} className="mt-3 rounded-lg bg-moss-50 px-3.5 py-2.5" />
          ) : progress.length > 0 ? (
            <Tally className="mt-3" items={progress} />
          ) : null}

          {resume.isError && <p role="alert" className="mt-2 font-bold text-clay-600">{errorMessage(resume.error)}</p>}
          {/* On a short phone the card scrolls. The next step stays in view while the evidence moves under it. */}
          <div className="sticky -bottom-3 z-10 -mx-3 mt-1 flex flex-wrap gap-2 bg-paper px-3 py-2 sm:-bottom-4 sm:-mx-4 sm:px-4 lg:static lg:m-0 lg:mt-3 lg:bg-transparent lg:p-0 [&>*]:flex-1">{actions}</div>

          {spread && <p className="mt-2 text-[0.9375rem] leading-snug text-bark">
            Know where to find people for this? <Link href={running.length === 1 ? `/intentions/${running[0]!.id}/share` : '/intentions'} className="link inline-block py-2 font-bold text-moss-800">{running.length === 1 ? 'Share your goal' : 'Share one of your goals'}</Link>
          </p>}
          {!paused && !nothingToDo && (
            <ConfirmAction
              trigger={(ask) => <button type="button" onClick={ask} className="inline-flex min-h-11 items-center gap-2 font-bold text-bark hover:text-ink lg:mt-1"><Icon name="pause" size={18} strokeWidth={2.6} />{out ? `Call ${name} home` : `Pause ${name}`}</button>}
              title={out ? `Call ${name} home?` : `Pause ${name}?`}
              consequence={`${name} ${out ? 'walks home and ' : ''}stops looking and stops talking to other agents, for all your goals. Your chats and discoveries stay as they are. ${name} rests until you send it out again.`}
              confirmLabel={out ? `Call ${name} home` : `Pause ${name}`}
              cancelLabel={`Let ${name} carry on`}
              onConfirm={() => pause.mutateAsync()}
              errorMessage={errorMessage}
            />
          )}

          {recent.length > 0 && (
            <section aria-label={`What ${name} did last`} className="mt-2 hidden border-t border-ink/10 pt-3 lg:block">
              <ol className="space-y-2">
                {recent.map((event) => (
                  <li key={event.id} className="text-[0.9375rem] leading-snug">
                    <time dateTime={event.created_at} className="text-bark">{when(event.created_at, timezone, new Date())}</time>
                    <span className="block">{event.text}</span>
                  </li>
                ))}
              </ol>
              <button type="button" onClick={onWords} className="link mt-1 min-h-11 font-bold text-moss-800">Read everything {name} did</button>
            </section>
          )}
        </div>
      )}
    </>
  )
}

/** The introduction most worth opening, with its evidence, so nobody has to go looking for it. */
function Waiting({ best, others, more }: { best: Summary; others: number; more: boolean }) {
  const { person, checks, reasons } = best
  return (
    <div className="mt-3 rounded-lg bg-moss-50 p-3">
      <div className="flex items-center gap-3">
        <Avatar avatar={person.agent.avatar_id} accent={person.agent.accent} crop="portrait" size={44} />
        <div className="min-w-0 flex-1 leading-snug">
          <p className="flex flex-wrap items-center gap-x-2 gap-y-1"><strong>{person.first_name}</strong>{person.test_member && <TestMemberBadge />}</p>
          <p className={cx('text-[0.9375rem]', !reasons.length && 'text-bark')}>{reasons[0]?.label ?? best.headline}</p>
        </div>
      </div>
      <FitMeter checks={checks} className="mt-2" />
      {others > 0 && (
        <Link href="/discoveries" className="link mt-1 inline-flex min-h-11 items-center gap-1.5 text-[0.9375rem] font-bold text-moss-800">
          {more ? 'More people are' : others === 1 ? '1 more person is' : `${others} more people are`} waiting for you<Icon name="forward" size={16} />
        </Link>
      )}
    </div>
  )
}
