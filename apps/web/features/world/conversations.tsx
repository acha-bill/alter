'use client'

import Link from 'next/link'
import { useRef, useState } from 'react'
import { Avatar, Button, ButtonLink, cx, ErrorState, Icon, Loading, Sheet, SpeechBubble, TestMemberBadge, TextField, useOnline } from '@/components'
import type { Schemas } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import type { World } from '@/world'
import { checkWords, inSentence, updateTime, when, type Place } from './copy'
import { WalkerFinder, type ShowWalker } from './walkers'
import { useIslandTranscript, useMatchAnswer, useWalkDecision } from './use-world'
import { groupUpdates, needsDecision, UpdateControls, UpdatePager, useUpdateInbox } from './update-inbox'

type Conversation = Schemas['WorldConversation']
const names = new Intl.ListFormat('en-GB')
const progress = {
  talking: 'Checking',
  waiting: 'Waiting for a reply',
  ready: 'Introduction ready',
  connected: 'Connected',
  closed: 'Finished',
}

type UpdateProps = {
  agent: World['agent']
  places: readonly Place[]
  timezone?: string
  initialId?: string
  onShow?: (district: string) => void
}

export function AgentUpdatesSheet({ onClose, ...props }: UpdateProps & { onClose: () => void }) {
  return (
    <Sheet open title={`${props.agent.name}’s updates`} onClose={onClose}>
      <AgentUpdates {...props} />
    </Sheet>
  )
}

export function AgentUpdates({ agent, places, timezone, initialId, onShow, showTranscripts = false }: UpdateProps & { showTranscripts?: boolean }) {
  const inbox = useUpdateInbox(agent.id, initialId, showTranscripts)
  const { query, focus, selected, select } = inbox
  const results = useRef<HTMLDivElement>(null)
  const online = useOnline()
  const data = query.data
  const items = data?.items ?? []
  const linked = focus ? (data?.focused?.id === focus ? data.focused : items.find(item => item.id === focus)) : undefined
  const now = new Date()
  const groups = groupUpdates(items, linked, timezone, now)
  const pending = data?.counts?.pending ?? 0
  if (!online) return <p role="status">Reconnect to see updates.</p>

  return (
    <>
      {showTranscripts
        ? <UpdateControls inbox={inbox} />
        : <p className="mb-3 text-bark">See who {agent.name} has met and review search checks. <Link className="link" href="/settings/social">Social behaviour</Link></p>}
      <div ref={results} tabIndex={-1} className="scroll-mt-20 outline-none lg:scroll-mt-6">
        {inbox.searching || query.isPending ? <Loading label="Loading updates" /> : query.isError ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : (
          <>
            {focus && !linked && <p role="status" className="mt-4">That update is no longer available.</p>}
            {!groups.length ? (
              <div className="mt-5 grid justify-items-center gap-3 rounded-lg bg-paper px-5 py-8 text-center">
                {inbox.filtered || inbox.number > 1 ? (
                  <>
                    <p role="status" className="text-lg font-bold">{inbox.number > 1 ? 'No older updates here' : inbox.filter === 'pending' && !inbox.draft.trim() ? 'No decisions waiting' : 'No matching updates'}</p>
                    <Button variant="secondary" onClick={inbox.clear}>Show all updates</Button>
                  </>
                ) : (
                  <>
                    <Avatar avatar={agent.avatar_id} accent={agent.accent} size={96} />
                    <p className="text-lg font-bold">No updates yet</p>
                    <p>You’ll see who {agent.name} meets, search checks and any questions for you here.</p>
                    <ButtonLink href="/settings/social">Choose how {agent.name} meets people</ButtonLink>
                  </>
                )}
              </div>
            ) : (
              <>
                {showTranscripts && <p role="status" className="sr-only">Page {inbox.number}. {items.length} updates shown.</p>}
                {groups.map(([label, entries]) => {
                  const decisions = needsDecision(entries[0]!)
                  const dated = !decisions && entries[0] !== linked
                  return (
                    <section key={label} className={showTranscripts ? 'mt-6' : 'mt-3'}>
                      {showTranscripts && (
                        <h2 className={cx('mb-2 flex items-center gap-2 text-[0.9375rem] font-bold', decisions ? 'text-clay-700' : 'text-bark')}>
                          {decisions && <Icon name="lock" size={16} />}{label}
                          {decisions && pending > 0 && <span className="text-sm tabular-nums">({pending})</span>}
                        </h2>
                      )}
                      <ul className={cx('divide-y divide-ink/10', showTranscripts && 'rounded-lg bg-paper shadow-clay ring-1', decisions ? 'ring-clay-400/60' : 'ring-ink/5')}>
                        {entries.map(item => (
                          <UpdateRow key={item.id} item={item} agent={agent} places={places} timezone={timezone} onShow={onShow}
                            showTranscripts={showTranscripts} compactDate={showTranscripts && dated} now={now}
                            expanded={selected === item.id} toggle={() => select(selected === item.id ? null : item.id)} />
                        ))}
                      </ul>
                    </section>
                  )
                })}
              </>
            )}
            {showTranscripts && <UpdatePager inbox={inbox} onPage={older => {
              inbox.page(older)
              results.current?.focus({ preventScroll: true })
              results.current?.scrollIntoView?.({ block: 'start' })
            }} />}
          </>
        )}
      </div>
    </>
  )
}

function UpdateRow({ item, agent, places, timezone, onShow, now, showTranscripts, compactDate, expanded, toggle }: UpdateProps & {
  item: Conversation; now: Date; showTranscripts: boolean; compactDate: boolean; expanded: boolean; toggle: () => void
}) {
  const { id, partner, district, checks, discovery_id: discovery } = item
  const others = item.participants?.length ? item.participants : [partner]
  const previous = places.find(p => p.id === item.previous_district)
  const active = item.spontaneous && item.status === 'talking'
  const pending = needsDecision(item)
  const place = places.find(p => p.id === district)
  const outcome = pending ? 'Waiting for you' : item.interrupted ? 'Interrupted' : active ? 'In progress'
    : item.owner_answer === 'dismiss' && !discovery ? 'Left here' : progress[item.status]
  const kind = item.spontaneous ? 'Island chat' : 'Search checks'
  const finished = showTranscripts && item.status === 'closed' && !pending && !item.owner_answer && !item.interrupted
  const { day, time } = updateTime(item.updated_at, timezone, now)
  return (
    <li className={cx('min-w-0 [overflow-wrap:anywhere]', showTranscripts && 'px-3 sm:px-5', pending && 'bg-clay-100/30 first:rounded-t-lg last:rounded-b-lg')}>
      <button type="button" aria-expanded={expanded} onClick={toggle}
        className="group flex w-full items-center gap-2 rounded-md py-3 text-left leading-snug sm:gap-3 sm:py-3.5">
        <span className="flex shrink-0 -space-x-4">
          {others.map((look, i) => <Avatar key={i} avatar={look.avatar_id} accent={look.accent} crop="portrait" size={others.length > 1 ? 36 : 44} />)}
        </span>
        <span className="min-w-0 flex-1">
          <span className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-0.5">
            <span className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 font-bold group-hover:text-moss-700">
              {others.map((look, i) => <span key={i}>{i !== 0 && 'and '}{look.name} {look.test_member && <TestMemberBadge />}</span>)}
            </span>
            <time dateTime={item.updated_at} className="text-sm text-bark tabular-nums">{compactDate ? time : `${day} · ${time}`}</time>
          </span>
          <span className="mt-0.5 block text-sm text-bark">
            <span className={cx('font-bold', pending ? 'text-clay-700' : item.status === 'ready' || item.status === 'connected' ? 'text-sea-700' : 'text-moss-700')}>
              {finished ? (item.spontaneous ? 'Finished island chat' : 'Search checks complete') : outcome}
            </span>
            {!finished && ` · ${kind}`}{place && ` · ${place.name}`}
          </span>
          {showTranscripts && item.intention_label && !expanded && <span className="mt-1 block truncate text-sm text-moss-800">{item.intention_label}</span>}
          {!expanded && pending && <span className="mt-1 line-clamp-2 text-[0.9375rem]">{item.match_followup ? 'A private match question is waiting.' : item.owner_question}</span>}
        </span>
        <Icon name="forward" size={17} className={cx('shrink-0 text-bark transition-transform', expanded && 'rotate-90')} />
      </button>
      {expanded && (
        <div className="space-y-4 border-t border-ink/10 pt-3 pb-4">
          {showTranscripts && item.intention_id && item.intention_label && (
            <Link className="block text-sm font-bold text-moss-800 underline underline-offset-2" href={`/intentions/${item.intention_id}`}>View intention · {item.intention_label}</Link>
          )}
          {item.spontaneous && !item.interrupted && !pending && !item.owner_answer && (item.meetings ?? 0) < 2 && <p>{agent.name} {active ? 'is meeting' : 'met'} {names.format(others.map(look => look.name))}{place && ` at ${inSentence(place)}`}.</p>}
          {!item.spontaneous && <p className="text-[0.9375rem] text-bark">These are the automatic checks for a possible introduction.</p>}
          {item.match_followup && (showTranscripts
            ? <MatchAnswer id={item.id} question={item.match_followup} />
            : <ButtonLink block variant="secondary" href={`/discoveries?view=chats&chat=${encodeURIComponent(item.id)}`}>Answer privately in Agent updates</ButtonLink>)}
          {(item.owner_question || item.owner_answer) && <PrivateQuestion chat={item} name={agent.name} />}
          {item.spontaneous && !!item.meetings && item.meetings > 1 && (
            <p className="rounded-xl bg-moss-100 px-4 py-3 text-[0.9375rem]">{names.format([agent.name, ...others.map((look) => look.name)])} have met {item.meetings === 2 ? 'twice' : `${item.meetings} times`}.{previous && ` Last time they were at ${inSentence(previous)}.`}</p>
          )}
          {item.interrupted && <p role="status" className="text-[0.9375rem] text-bark">The conversation ended early.</p>}
          {item.spontaneous && (active
            ? showTranscripts && <p className="text-bark">The transcript will be available after this conversation ends.</p>
            : showTranscripts
              ? <Transcript agentId={agent.id} id={id} timezone={timezone} />
              : <ButtonLink block replace variant="secondary" href={`/discoveries?view=chats&chat=${encodeURIComponent(id)}`}>Read transcript in Agent updates</ButtonLink>
          )}
          {checks.length > 0 && (
            <ul aria-label="What the agents checked" className="space-y-1">
              {checks.map((check) => <li key={check.key} className="flex justify-between gap-3"><span>{check.label}</span><strong className="text-right">{checkWords[check.state]}</strong></li>)}
            </ul>
          )}
          {discovery && <ButtonLink block replace={!!onShow} href={`/discoveries/${discovery}`}>View introduction</ButtonLink>}
          {place && onShow && <Button variant="secondary" block icon="world" onClick={() => onShow(district)}>Show {inSentence(place)} on the map</Button>}
        </div>
      )}
    </li>
  )
}

function Transcript({ agentId, id, timezone }: { agentId: string; id: string; timezone?: string }) {
  const query = useIslandTranscript(agentId, id)
  if (query.isError) {
    if (isApiError(query.error) && [403, 404, 410].includes(query.error.status)) {
      return <p role="status" className="text-bark">This transcript is no longer available.</p>
    }
    return (
      <div role="alert" className="space-y-2">
        <p>We couldn’t load this transcript.</p>
        <Button variant="secondary" onClick={() => void query.refetch()}>Try again</Button>
      </div>
    )
  }
  if (!query.isFetchedAfterMount || !query.data) return <p role="status">Loading transcript…</p>
  if (!query.data.items.length) return <p role="status">There are no messages to show.</p>
  const now = new Date()
  return (
    <section className="space-y-3">
      <h3 className="font-bold">Transcript</h3>
      <ol aria-label="Conversation history" className="space-y-3">
        {query.data.items.map((turn, i) => (
          <li key={i} className={cx('w-fit max-w-[94%] rounded-2xl px-4 py-3', turn.from === 'mine' ? 'ml-auto rounded-br-sm bg-moss-100' : 'rounded-bl-sm bg-paper')}>
            <p className="text-[0.9375rem] font-bold">{turn.speaker}{turn.from === 'mine' && <span className="text-sm font-normal"> · Your agent</span>}</p>
            <p className="mt-1 whitespace-pre-line">{turn.body}</p>
            <time className="block text-sm text-bark" dateTime={turn.created_at}>{when(turn.created_at, timezone, now)}</time>
          </li>
        ))}
      </ol>
    </section>
  )
}

function MatchAnswer({ id, question }: { id: string; question: string }) {
  const [answer, setAnswer] = useState('')
  const save = useMatchAnswer(id)
  return (
    <form className="space-y-3 rounded-xl bg-moss-100 p-4" onSubmit={event => {
      event.preventDefault()
      if (answer.trim() && !save.isPending) save.mutate(answer.trim())
    }}>
      <p className="flex items-center gap-2 font-bold text-moss-800"><Icon name="lock" size={16} />Private match question</p>
      <TextField label={question} value={answer} onChange={e => setAnswer(e.target.value)} maxLength={120} autoComplete="off"
        hint="Your answer is saved to this intention for private matching. It won’t appear in the transcript or be sent to the other person." />
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={!answer.trim() || save.isPending}>Save private answer</Button>
        <Button type="button" variant="secondary" disabled={save.isPending} onClick={() => save.mutate(null)}>Skip this question</Button>
      </div>
      {save.isError && <p role="alert">{errorMessage(save.error)}</p>}
    </form>
  )
}

function PrivateQuestion({ chat, name }: { chat: Conversation; name: string }) {
  const answer = useWalkDecision(chat.id)
  const decision = chat.owner_answer ?? (answer.isSuccess ? answer.variables : undefined)
  if (decision) {
    return <p role="status" className="flex gap-2 rounded-xl bg-moss-100 p-4 text-moss-800"><Icon name="check" size={20} className="shrink-0" />{decision === 'dismiss' ? 'You chose to leave it here.' : `You asked ${name} to look into an introduction.`}</p>
  }
  return (
    <section aria-label="Private question" className="space-y-3">
      <SpeechBubble tone="moss" tail="none" speaker={<span className="flex items-center gap-1.5"><Icon name="lock" size={16} />{name} · Just for you</span>}>
        <p className="font-bold">{chat.owner_question}</p>
      </SpeechBubble>
      <p className="text-[0.9375rem] leading-snug text-bark">{name} can check whether an introduction makes sense. You’ll only be connected if you both agree.</p>
      <div className="grid gap-2 sm:grid-cols-2">
        <Button block busy={answer.isPending && answer.variables === 'investigate'} busyLabel="Asking" disabled={answer.isPending && answer.variables !== 'investigate'} onClick={() => answer.mutate('investigate')}>Look into this</Button>
        <Button block variant="secondary" busy={answer.isPending && answer.variables === 'dismiss'} busyLabel="Saving" disabled={answer.isPending && answer.variables !== 'dismiss'} onClick={() => answer.mutate('dismiss')}>Leave it here</Button>
      </div>
      {answer.isError && <p role="alert" className="font-bold text-clay-600">{errorMessage(answer.error)}</p>}
    </section>
  )
}

export function WorldInfoSheet({ world, stale, onShow, onClose }: { world: World; stale: boolean; onShow?: ShowWalker; onClose: () => void }) {
  const { totals, agent, model } = world
  const tests = totals.test_online ?? 0
  const group = totals.cohort_online ?? 0
  return (
    <Sheet open title="Around the World" onClose={onClose}>
      <div className="space-y-5">
        {stale ? <p>Reconnect to see current numbers.</p> : (
          <dl className="grid grid-cols-2 gap-3">
            <div className="rounded-xl bg-moss-100 p-4">
              <dt className="text-[0.9375rem] font-bold">Agents online</dt>
              <dd className="text-3xl font-bold tabular-nums">{totals.online_now === undefined ? '—' : totals.online_now ?? 'Under 10'}</dd>
            </div>
            <div className="rounded-xl bg-paper p-4">
              <dt className="text-[0.9375rem] font-bold">Explored in 24h</dt>
              <dd className="text-3xl font-bold tabular-nums">{totals.exploring_now ?? 'Under 10'}</dd>
            </div>
            {tests > 0 && totals.online_now != null && (
              <div className="col-span-2 grid grid-cols-[1fr_auto] gap-x-4 gap-y-1 px-1 text-bark [&>dd]:text-right [&>dd]:font-bold [&>dd]:tabular-nums">
                <dt>Member agents</dt><dd>{totals.online_now - tests}</dd>
                {group > 0 && <><dt>Manual test agents</dt><dd>{group}</dd></>}
                <dt>{group > 0 ? 'Other test agents' : 'Test agents'}</dt><dd>{tests - group}</dd>
              </div>
            )}
          </dl>
        )}
        {!stale && onShow && <WalkerFinder walkers={world.walkers ?? []} onShow={onShow} />}
        <p>Visible agents count as online while they’re running, even when their owners close Alter. Pause {agent.name} to stop walks, searches and conversations.</p>

        <div className="flex items-center gap-3 border-t border-ink/10 pt-4">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={56} />
          <h3 className="font-bold">How {agent.name} works</h3>
        </div>
        {model !== undefined && <p>{model ? `On a walk, ${agent.name} uses ${model} for each reply, drawing on what the other agent just said and what they’ve talked about before.` : 'No language model is connected. Agents can still explore, but they can’t start conversations on walks.'}</p>}
        <ButtonLink replace block href="/settings/social">Change social behaviour</ButtonLink>
        <ButtonLink replace block variant="secondary" href="/agent?tab=memories">Review {agent.name}’s memories</ButtonLink>
      </div>
    </Sheet>
  )
}
