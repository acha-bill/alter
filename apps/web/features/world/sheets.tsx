'use client'

import { useState } from 'react'
import { Avatar, Banner, Button, ButtonLink, cx, EmptyState, Icon, Sheet, SpeechBubble, TestMemberBadge, useToast } from '@/components'
import { errorMessage } from '@/lib/api/errors'
import type { Schemas } from '@/lib/api/client'
import { agentLabel, companions, type AgentLook, type World, type WorldEvent } from '@/world'
import { activityTitle, checkWords, inSentence, isOut, isStrolling, landmark, PLACES, whatHappensAt, whereabouts, when, type Place } from './copy'
import { useAskForUpdate, useIntentionAction } from './use-world'

type Intention = Schemas['Intention']

/** What the agent is doing now: who with, what is settled, and what the member can do about it. */
export function ActivitySheet({ onTalks, world, intention, onClose, onShow, onWords }: { world: World; intention?: Intention; onClose: () => void; onShow: () => void; onWords: () => void; onTalks: () => void }) {
  const { agent, activity } = world
  const { partner, checks = [] } = activity
  const others = companions(activity)
  const ask = useAskForUpdate()
  const change = useIntentionAction()
  const toast = useToast()
  const { name } = agent
  const working = !activity.encounter_id && isOut(world) && !isStrolling(world) && activity.state !== 'returning'

  function stop(id: string) {
    change.mutate({ id, action: 'pause' }, {
      onSuccess: () => {
        onClose()
        toast({
          message: `${name} stopped looking for this.`,
          action: { label: 'Start it again', onClick: () => change.mutate({ id, action: 'resume' }, { onError: (error) => toast({ message: errorMessage(error), tone: 'problem' }) }) },
        })
      },
    })
  }

  return (
    <Sheet open onClose={onClose} title={activityTitle(world)}>
      <div className="space-y-6">
        <div className="flex flex-wrap items-end gap-1">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} size={others.length > 1 ? 76 : 104} />
          {others.map((look, i) => <Avatar key={i} avatar={look.avatar_id} accent={look.accent} size={others.length > 1 ? 76 : 104} className="-scale-x-100" />)}
          <p className="min-w-0 flex-[1_1_9rem] pb-2 pl-3 leading-snug">{isStrolling(world) ? `${name} is taking a walk around the island. A walk doesn’t start a search. You can choose whether ${name} stops to chat along the way.` : activity.text}</p>
        </div>
        {others.map((look, i) => look.test_member && <p key={i} className="flex flex-wrap items-center gap-2">{look.name}’s owner is a <TestMemberBadge /></p>)}

        {intention && (
          <p>
            <span className="block text-[0.9375rem] font-bold text-clay-600">What this is for</span>
            {intention.objective}
          </p>
        )}

        {checks.length > 0 && (
          <section aria-labelledby="world-checks">
            <h3 id="world-checks" className="mb-2 text-[0.9375rem] font-bold text-clay-600">What {name} has checked</h3>
            <ul className="divide-y divide-ink/10 rounded-lg bg-paper px-4 shadow-clay">
              {checks.map((check) => (
                <li key={check.key} className="flex items-center gap-3 py-3">
                  <span aria-hidden="true" className={cx('grid size-7 shrink-0 place-items-center rounded-full', check.state === 'met' ? 'bg-moss-600 text-paper' : check.state === 'unmet' ? 'bg-clay-600 text-paper' : 'border-2 border-dashed border-bark')}>
                    {check.state !== 'unknown' && <Icon name={check.state === 'met' ? 'check' : 'close'} size={16} />}
                  </span>
                  <span className="min-w-0 flex-1 leading-snug">{check.label}</span>
                  <span className="shrink-0 text-[0.9375rem] font-bold text-bark">{checkWords[check.state]}</span>
                </li>
              ))}
            </ul>
          </section>
        )}

        {ask.data && <SpeechBubble speaker={name} tail="none" tone="moss">{ask.data.reply.body}</SpeechBubble>}
        {(ask.isError || change.isError) && <Banner tone="problem">{errorMessage(ask.error ?? change.error)}</Banner>}

        <div className="grid gap-3">
          {partner && <Button block icon="chats" variant="secondary" onClick={onTalks}>See {name}’s conversations</Button>}
          {(activity.encounter_id || isStrolling(world)) && <ButtonLink block replace variant="secondary" href="/settings/social">Change social behaviour</ButtonLink>}
          {working ? (
            <>
              <Button block busy={ask.isPending} busyLabel={`${name} is answering`} onClick={() => ask.mutate({ intentionId: activity.intention_id ?? null, objective: intention?.objective })}>
                Ask for an update
              </Button>
              <ButtonLink block replace variant="secondary" href={activity.intention_id ? `/agent?intention=${activity.intention_id}` : '/agent'}>
                Give instructions
              </ButtonLink>
              {activity.intention_id && (
                <Button block variant="secondary" busy={change.isPending} onClick={() => stop(activity.intention_id!)} next={`${name} stops looking for this now. Your other intentions carry on, and you can start this one again.`}>
                  Stop exploring
                </Button>
              )}
            </>
          ) : (
            <>
              <ButtonLink block replace href="/agent">Talk to {name}</ButtonLink>
              <ButtonLink block replace variant="secondary" href="/agent?tab=memories">Review {name}’s memories</ButtonLink>
              <ButtonLink block replace variant="secondary" href="/intentions">See your intentions</ButtonLink>
            </>
          )}
          <Button block variant="quiet" onClick={onWords}>Read what {name} has done</Button>
          <Button block variant="quiet" onClick={onShow}>Show {name} on the map</Button>
        </div>
      </div>
    </Sheet>
  )
}

/** What a place is for, whether the agent is there, and what each action starts. */
export function DistrictSheet({ events, timezone, onVisit, onReplay, place, places, world, onClose, onShow }: { events: readonly WorldEvent[]; timezone?: string; onVisit?: (id: string) => void; onReplay?: (event: WorldEvent) => void; place: Place; places: readonly Place[]; world: World; onClose: () => void; onShow: () => void }) {
  const { agent, activity } = world
  const { name } = agent
  const here = whereabouts(world)
  const elsewhere = places.find((item) => item.id === here)
  const visitors = world.walkers?.filter(walker => walker.district === place.id) ?? []
  const recent = events.filter((event) => event.district === place.id).slice(-3).reverse()
  return (
    <Sheet open onClose={onClose} title={place.name}>
      <div className="space-y-6">
        <div>
          <p className="font-bold text-clay-600">{landmark(place.id)?.neighbourhood} · {place.purpose}</p>
          <p className="mt-1.5">{whatHappensAt(place, name)}</p>
        </div>
        <div className="flex items-center gap-4 rounded-lg bg-paper px-4 py-3.5 shadow-clay">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={56} />
          <p className="min-w-0 leading-snug">
            {here === place.id || !elsewhere || activity.state === 'returning' ? activity.text : `${name} is at ${inSentence(elsewhere)} right now.`}
          </p>
        </div>
        {visitors.length > 0 && <section>
          <h3 className="font-bold">On a walk here</h3>
          <p className="mt-1">{visitors.map(item => agentLabel(item.look)).join(', ')}</p>
        </section>}
        {recent.length > 0 && (
          <section>
            <h3 className="font-bold">{name}’s recent activity here</h3>
            <ol className="divide-y divide-ink/10">
              {recent.map((event) => (
                <li key={event.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
                  <div className="min-w-0 flex-[1_1_12rem]">
                    <time dateTime={event.created_at} className="block text-sm text-bark">{when(event.created_at, timezone, new Date())}</time>
                    {event.text}
                  </div>
                  {onReplay && <Button variant="secondary" onClick={() => onReplay(event)}>Replay</Button>}
                </li>
              ))}
            </ol>
          </section>
        )}
        <div className="grid gap-3">
          {place.id === 'home' ? (
            <>
              <ButtonLink block replace href="/agent">Talk to {name}</ButtonLink>
              <ButtonLink block replace variant="secondary" href="/agent?tab=memories">Review {name}’s memories</ButtonLink>
              <ButtonLink block replace variant="secondary" href="/intentions">See your intentions</ButtonLink>
            </>
          ) : (
            <ButtonLink block replace href={`/agent?district=${place.id}`}>
              Ask {name} to look here
            </ButtonLink>
          )}
          {onVisit && <Button block variant="secondary" icon="world" onClick={() => onVisit(place.id)}>Explore {inSentence(place)} up close</Button>}
          <Button block variant="quiet" onClick={onShow}>Show {name} on the map</Button>
        </div>
      </div>
    </Sheet>
  )
}

/** Another connected person's agent. */
export function NeighbourSheet({ look, agentName, onClose }: { look: AgentLook; agentName: string; onClose: () => void }) {
  return (
    <Sheet open onClose={onClose} title={look.name}>
      <div className="space-y-6">
        <div className="flex items-end gap-4">
          <Avatar avatar={look.avatar_id} accent={look.accent} size={120} />
          <div className="min-w-0 pb-2">
            {look.test_member && <TestMemberBadge className="mb-2" />}
            <p>You’re connected with {look.name}’s owner. The map shows {look.name} as a familiar face.</p>
          </div>
        </div>
        <p className="text-bark">Only you see what {agentName} is working on. {look.name}’s position is private to their owner, too.</p>
        <ButtonLink block replace href="/chats">Go to your chats</ButtonLink>
      </div>
    </Sheet>
  )
}

/** Everything the map shows, as text. */
export function WordsSheet({ world, events, timezone, canPlay, onPlay, onClose, loading }: { world: World; events: readonly WorldEvent[]; timezone?: string; canPlay: boolean; onPlay: () => void; onClose: () => void; loading: boolean }) {
  const { agent, activity, neighbours, totals } = world
  const newest = [...events].reverse().slice(0, 60)
  const now = new Date()
  return (
    <Sheet open onClose={onClose} title="Your World in words">
      <div className="space-y-7">
        <section>
          <h3 className="font-bold">Now</h3>
          <p className="mt-1">{activity.text}</p>
          {activity.partner && <p className="mt-1">{activityTitle(world)}. {companions(activity).some((look) => look.test_member) && <TestMemberBadge />}</p>}
        </section>
        <section>
          <h3 className="font-bold">Agents you’re connected to</h3>
          <p className="mt-1">
            {neighbours.length ? `${neighbours.map((item) => agentLabel(item.look)).join(', ')}. They belong to people you are connected with.` : 'Nobody yet. Agents of people you connect with will appear here.'}
          </p>
          {totals.exploring_now !== null && <p className="mt-1">{totals.exploring_now} agents went out in the whole World in the last day.</p>}
        </section>
        <section>
          {!!world.walkers?.length && <details className="mb-6">
            <summary className="cursor-pointer font-bold">Agents on public walks ({world.walkers.length})</summary>
            <ul className="mt-2 space-y-2">
              {world.walkers.map(w => <li key={w.id}>{agentLabel(w.look)} · {landmark(w.district)?.name}</li>)}
            </ul>
          </details>}
          <h3 className="font-bold">What {agent.name} did</h3>
          {newest.length > 0 ? (
            <>
              {canPlay && (
                <div className="mt-3"><Button variant="secondary" onClick={onPlay} next={`${agent.name} acts out the latest moments below. You can stop at any time.`}>Watch it on the map</Button></div>
              )}
              <ol className="mt-4 space-y-4 border-l-2 border-dashed border-clay-400 pl-5">
                {newest.map((event) => (
                  <li key={event.id}>
                    <time dateTime={event.created_at} className="block text-[0.9375rem] text-bark">{when(event.created_at, timezone, now)}</time>
                    {event.text}
                  </li>
                ))}
              </ol>
            </>
          ) : loading ? (
            <p role="status" className="mt-1">Reading what happened</p>
          ) : (
            <EmptyState title="Nothing yet" className="py-4">When {agent.name} starts looking for something, each step is written down here.</EmptyState>
          )}
        </section>
      </div>
    </Sheet>
  )
}

/** Search stays on the map. A result moves the camera, never the agent. */
export function FindPlaceSheet({ onVisit, onClose }: { onVisit: (id: string) => void; onClose: () => void }) {
  const [query, setQuery] = useState('')
  const [index, setIndex] = useState(0)
  const normalize = (text: string) => text.toLowerCase().normalize('NFD').replace(/[^a-z0-9]/g, '')
  const q = normalize(query)
  const matches = q ? PLACES.filter(p => normalize(p.name).includes(q) || normalize(p.purpose).includes(q))
    .sort((a, b) => Number(normalize(b.name).startsWith(q)) - Number(normalize(a.name).startsWith(q))) : []
  const found = matches[index]
  return (
    <Sheet open onClose={onClose} title="Find a place">
      <form className="space-y-4" onSubmit={event => { event.preventDefault(); if (found) onVisit(found.id) }}>
        <label className="block font-bold">Where do you want to go?
          <input type="search" value={query} onChange={event => { setQuery(event.target.value); setIndex(0) }}
            placeholder="Try the bakery or a basketball court" className="mt-2 block min-h-12 w-full rounded-lg border border-bark/50 bg-paper px-3 py-2 text-base font-normal" />
        </label>
        <div aria-live="polite">
          {found ? <><p className="text-sm font-bold text-moss-700">{found.neighbourhood}</p>
            <p className="text-xl font-bold">{found.name}</p>
            {matches.length > 1 && <p>{index + 1} of {matches.length} places</p>}</>
            : <p>{q ? 'No place found. Try a shorter name.' : 'Search the 60 places on the island. Your agent will carry on while you explore.'}</p>}
        </div>
        {found && <Button block type="submit" icon="world">Show {found.name} on the map</Button>}
        {matches.length > 1 && <Button block type="button" variant="secondary" onClick={() => setIndex((index + 1) % matches.length)}>Next place</Button>}
      </form>
    </Sheet>
  )
}
