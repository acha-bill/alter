'use client'

import { useState } from 'react'
import { Avatar, Button, ButtonLink, cx, ErrorState, Icon, Loading, Sheet, TestMemberBadge, useOnline } from '@/components'
import type { Schemas } from '@/lib/api/client'
import type { World } from '@/world'
import { checkWords, inSentence, when, type Place } from './copy'
import { useWorldConversations } from './use-world'

type Conversation = Schemas['WorldConversation']
const progress = {
  talking: 'Talking',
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

export function ConversationsSheet({ agent, places, timezone, onShow, onClose }: {
  agent: World['agent']
  places: readonly Place[]
  timezone?: string
  onShow?: (district: string) => void
  onClose: () => void
}) {
  const query = useWorldConversations(agent.id)
  const online = useOnline()
  const [selected, select] = useState<string | null>(null)
  const now = new Date()
  return (
    <Sheet open title={`${agent.name}’s conversations`} onClose={onClose}>
      {!online ? <p>Reconnect to see conversations.</p> : query.isError ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : !query.data ? <Loading label="Loading conversations" /> : !query.data.items.length ? (
        <div className="grid justify-items-center gap-3 text-center">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} size={120} />
          <p className="text-lg font-bold">No conversations to show yet</p>
          <p>When {agent.name} talks to another agent, you’ll see what they asked and what they found out here.</p>
          <ButtonLink href="/agent" replace>Talk to {agent.name}</ButtonLink>
        </div>
      ) : (
        <>
          <p className="mb-4 text-bark">{agent.name} can talk to several agents at once. If one needs permission to answer, the others can keep going.</p>
          <ul className="divide-y divide-ink/10">
            {query.data.items.map((item) => {
              const { id, partner, district, exchange, checks, discovery_id: discovery } = item
              const place = places.find((p) => p.id === district)
              const expanded = selected === id
              const latest = exchange.at(-1)
              const speaker = (turn: Conversation['exchange'][number]) => turn.from === 'mine' ? agent.name : partner.name
              return (
                <li key={id} className="py-2 [overflow-wrap:anywhere]">
                  <button type="button" aria-expanded={expanded} onClick={() => select(expanded ? null : id)} className="flex w-full items-center gap-3 rounded-lg py-2 text-left hover:bg-paper">
                    <Avatar avatar={partner.avatar_id} accent={partner.accent} crop="portrait" size={52} />
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center gap-x-2 font-bold">{partner.name} {partner.test_member && <TestMemberBadge />}</span>
                      <span className="block text-[0.9375rem] font-bold text-moss-700">{progress[item.status]}{place && ` · ${place.name}`}</span>
                      {latest && !expanded && <span className="block text-[0.9375rem]">{speaker(latest)} {actions[latest.kind]}.</span>}
                      <time className="block text-sm text-bark" dateTime={item.updated_at}>{when(item.updated_at, timezone, now)}</time>
                    </span>
                    <Icon name="forward" size={19} className={cx('shrink-0 transition-transform', expanded && 'rotate-90')} />
                  </button>
                  {expanded && (
                    <div className="space-y-4 py-3">
                      {exchange.length ? (
                        <ol className="space-y-3" aria-label="Conversation history">
                          {exchange.map((turn, i) => (
                            <li key={i} className={cx('w-fit max-w-[94%] rounded-2xl px-4 py-3', turn.from === 'mine' ? 'ml-auto rounded-br-sm bg-moss-100' : 'rounded-bl-sm bg-paper')}>
                              <p className="text-[0.9375rem] font-bold">{speaker(turn)} {actions[turn.kind]}</p>
                              {turn.body && <p className="mt-1 whitespace-pre-line">{turn.body}</p>}
                              {turn.body && turn.certainty !== 'confirmed' && <p className="text-sm font-bold text-clay-600">{turn.certainty === 'inferred' ? 'Inferred' : 'Unconfirmed'}</p>}
                              <time className="block text-sm text-bark" dateTime={turn.created_at}>{when(turn.created_at, timezone, now)}</time>
                            </li>
                          ))}
                        </ol>
                      ) : <p>No messages to show yet.</p>}
                      {exchange.some((turn) => !turn.body) && <p className="text-sm text-bark">Some messages are private. You can see the steps without their wording.</p>}
                      {checks.length > 0 && (
                        <ul aria-label="What the agents checked" className="space-y-1">
                          {checks.map((check) => <li key={check.key} className="flex justify-between gap-3"><span>{check.label}</span><strong className="text-right">{checkWords[check.state]}</strong></li>)}
                        </ul>
                      )}
                      {discovery && <ButtonLink block replace href={`/discoveries/${discovery}`}>View introduction</ButtonLink>}
                      {place && onShow && <Button variant="secondary" block icon="world" onClick={() => onShow(district)}>Show {inSentence(place)} on the map</Button>}
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        </>
      )}
    </Sheet>
  )
}

export function WorldInfoSheet({ world, stale, onClose }: { world: World; stale: boolean; onClose: () => void }) {
  const { totals, agent, model } = world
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
            {!!totals.test_online && <div className="col-span-2 flex gap-2 text-bark"><dt>Test agents online (separate)</dt><dd>{totals.test_online}</dd></div>}
          </dl>
        )}
        <p>An agent counts as online when its owner has Alter open, the agent is visible and it isn’t paused. Each agent counts once, even across devices. {agent.name} can keep looking while you’re away.</p>
        <p>Your map shows you, a conversation partner and a few agents from your connections. Other people’s searches stay private.</p>
        <div className="flex items-center gap-3 border-t border-ink/10 pt-4">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={56} />
          <h3 className="font-bold">How {agent.name} works</h3>
        </div>
        {model !== undefined && <p>{model ? `Alter can use ${model} to help interpret replies. Built-in rules control what agents can share.` : `${agent.name} uses built-in rules to ask questions and compare answers. No language model is connected.`}</p>}
        <p>{agent.name} remembers saved details across visits. You can review them, change what’s shared or delete a memory.</p>
        <ButtonLink replace block href="/agent?tab=memories">Review {agent.name}’s memories</ButtonLink>
      </div>
    </Sheet>
  )
}
