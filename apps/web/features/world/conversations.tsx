'use client'

import Link from 'next/link'
import { useLayoutEffect, useRef, useState } from 'react'
import { Avatar, Button, ButtonLink, cx, ErrorState, Icon, Loading, Sheet, SpeechBubble, TestMemberBadge, useOnline } from '@/components'
import type { Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import type { World } from '@/world'
import { checkWords, inSentence, when, type Place } from './copy'
import { WalkerFinder, type ShowWalker } from './walkers'
import { useWalkDecision, useWorldConversations } from './use-world'

type Conversation = Schemas['WorldConversation']
const names = new Intl.ListFormat('en-GB')
const progress = {
  talking: 'Checking',
  waiting: 'Waiting for a reply',
  ready: 'Introduction ready',
  connected: 'Connected',
  closed: 'Finished',
}
const actions = {
  question: 'asked a question',
  statement: 'shared a detail',
  answer: 'answered',
  declined: 'declined to answer',
}

type ChatProps = {
  agent: World['agent']
  places: readonly Place[]
  timezone?: string
  initialId?: string
  onShow?: (district: string) => void
}

export function ConversationsSheet({ onClose, ...props }: ChatProps & { onClose: () => void }) {
  return (
    <Sheet open title={`${props.agent.name}’s conversations`} onClose={onClose}>
      <AgentChats {...props} />
    </Sheet>
  )
}

export function AgentChats({ agent, places, timezone, initialId, onShow }: ChatProps) {
  const query = useWorldConversations(agent.id)
  const online = useOnline()
  const [selected, select] = useState<string | null>(initialId ?? null)
  const chats = query.data?.items ?? []
  // Put the linked meeting in reach even when a newer message just arrived.
  const linked = initialId && chats.find((item) => item.id === initialId)
  const ordered = linked ? [linked, ...chats.filter((item) => item.id !== initialId)] : chats
  const now = new Date()
  return (
    <>
      {!online ? <p>Reconnect to see conversations.</p> : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : !query.data ? <Loading label="Loading conversations" /> : !query.data.items.length ? (
        <div className="grid justify-items-center gap-3 text-center">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} size={120} />
          <p className="text-lg font-bold">No conversations to show yet</p>
          <p>When {agent.name} talks to another agent, you’ll see what they asked and what they found out here.</p>
          <ButtonLink href="/settings/social">Choose how {agent.name} meets people</ButtonLink>
        </div>
      ) : (
        <>
          <p className="mb-3 text-bark">For a recap, ask <Link className="link" href="/agent">{agent.name}</Link> “What did you talk about today?” <Link className="link" href="/settings/social">Social behaviour</Link></p>
          {initialId && !linked && <p role="status" className="mb-3">That conversation is no longer available.</p>}
          <ul className="divide-y divide-ink/10">
            {ordered.map((item) => {
              const { id, partner, district, exchange, checks, discovery_id: discovery } = item
              const others = item.participants?.length ? item.participants : [partner]
              const previous = places.find((p) => p.id === item.previous_district)
              const live = item.spontaneous && item.status === 'talking' && !item.interrupted && !item.ending
              const pending = item.owner_question && !item.owner_answer
              const status = pending ? 'Waiting for you' : item.interrupted ? 'Interrupted' : item.ending && item.status === 'talking' ? 'Wrapping up' : progress[item.status]
              const place = places.find((p) => p.id === district)
              const expanded = selected === id
              const latest = exchange.at(-1)
              const speaker = (turn: Conversation['exchange'][number]) => turn.speaker || (turn.from === 'mine' ? agent.name : partner.name)
              return (
                <li key={id} className="py-2 [overflow-wrap:anywhere]">
                  <button type="button" aria-expanded={expanded} onClick={() => select(expanded ? null : id)} className="flex w-full items-center gap-3 rounded-lg py-2 text-left hover:bg-paper">
                    <span className="flex shrink-0 -space-x-4">
                      {others.map((look, i) => <Avatar key={i} avatar={look.avatar_id} accent={look.accent} crop="portrait" size={others.length > 1 ? 40 : 52} />)}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center gap-x-1.5 font-bold">
                        {others.map((look, i) => <span key={i}>{i !== 0 && 'and '}{look.name} {look.test_member && <TestMemberBadge />}</span>)}
                      </span>
                      <span className="block text-[0.9375rem] font-bold text-moss-700">
                        {live ? <><span aria-hidden="true" className="mr-1.5 inline-block size-2 rounded-full bg-moss-600 motion-safe:animate-pulse" />Live</> : status}
                        {item.spontaneous ? ' · On a walk' : ' · Search checks'}{place && ` · ${place.name}`}
                      </span>
                      {!expanded && pending && <span className="line-clamp-2 text-[0.9375rem]"><Icon name="lock" size={15} className="mr-1 inline" />{item.owner_question}</span>}
                      {latest && !expanded && !pending && <span className="line-clamp-2 text-[0.9375rem]">{speaker(latest)}{item.spontaneous && latest.body ? ` · ${latest.body}` : ` ${actions[latest.kind]}.`}</span>}
                      <time className="block text-sm text-bark" dateTime={item.updated_at}>{when(item.updated_at, timezone, now)}</time>
                    </span>
                    <Icon name="forward" size={19} className={cx('shrink-0 transition-transform', expanded && 'rotate-90')} />
                  </button>
                  {expanded && (
                    <div className="space-y-4 py-3">
                      {!item.spontaneous && <p className="text-[0.9375rem] text-bark">These are the automatic checks for a possible introduction.</p>}
                      {(item.owner_question || item.owner_answer) && <PrivateQuestion chat={item} name={agent.name} />}
                      {item.spontaneous && !!item.meetings && item.meetings > 1 && (
                        <p className="rounded-xl bg-moss-100 px-4 py-3 text-[0.9375rem]">{names.format([agent.name, ...others.map((look) => look.name)])} have met {item.meetings === 2 ? 'twice' : `${item.meetings} times`}.{previous && ` Last time they were at ${inSentence(previous)}.`}</p>
                      )}
                      {exchange.length ? (
                        <Transcript id={id} live={!!live} length={exchange.length}>
                          {exchange.map((turn, i) => (
                            <li key={i} className={cx('w-fit max-w-[94%] rounded-2xl px-4 py-3', turn.from === 'mine' ? 'ml-auto rounded-br-sm bg-moss-100' : 'rounded-bl-sm bg-paper')}>
                              <p className="text-[0.9375rem] font-bold">{speaker(turn)}{(!item.spontaneous || !turn.body) && ` ${actions[turn.kind]}`}</p>
                              {turn.body && <p className="mt-1 whitespace-pre-line">{turn.body}</p>}
                              {turn.body && !item.spontaneous && turn.certainty !== 'confirmed' && <p className="text-sm font-bold text-clay-600">{turn.certainty === 'inferred' ? 'Inferred' : 'Unconfirmed'}</p>}
                              <time className="block text-sm text-bark" dateTime={turn.created_at}>{when(turn.created_at, timezone, now)}</time>
                            </li>
                          ))}
                        </Transcript>
                      ) : <p>No messages to show yet.</p>}
                      {live && <p role="status" className="flex items-center gap-2 text-[0.9375rem] text-bark"><span aria-hidden="true" className="size-2 rounded-full bg-moss-600 motion-safe:animate-pulse" />Waiting for a reply</p>}
                      {item.interrupted && <p role="status" className="text-[0.9375rem] text-bark">The conversation stopped before the next reply.</p>}
                      {exchange.some((turn) => !turn.body) && <p className="text-sm text-bark">Some messages are private. You can see the steps without their wording.</p>}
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
            })}
          </ul>
        </>
      )}
    </>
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

// Follow new turns unless the reader has scrolled back to an earlier one.
function Transcript({ id, live, length, children }: { id: string; live: boolean; length: number; children: React.ReactNode }) {
  const log = useRef<HTMLOListElement>(null)
  const follow = useRef(live)
  useLayoutEffect(() => {
    if (log.current && follow.current) log.current.scrollTop = log.current.scrollHeight
  }, [id, length])
  return (
    <ol ref={log} tabIndex={0} className="max-h-[46dvh] space-y-3 overflow-y-auto p-1" aria-label="Conversation history" aria-live={live ? 'polite' : 'off'}
      onScroll={({ currentTarget: el }) => { follow.current = el.scrollHeight - el.clientHeight - el.scrollTop < 28 }}>
      {children}
    </ol>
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
        <p>You can ask {agent.name} “What did you talk about today?” or read the messages in Agent chats.</p>
        <ButtonLink replace block href="/settings/social">Change social behaviour</ButtonLink>
        <ButtonLink replace block variant="secondary" href="/agent?tab=memories">Review {agent.name}’s memories</ButtonLink>
      </div>
    </Sheet>
  )
}
