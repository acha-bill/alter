'use client'

import { Avatar, Banner, Button, ButtonLink, cx, EmptyState, Icon, Sheet, SpeechBubble, TestMemberBadge, useToast } from '@/components'
import { errorMessage } from '@/lib/api/errors'
import type { Schemas } from '@/lib/api/client'
import type { AgentLook, World, WorldEvent } from '@/world'
import { activityTitle, checkWords, inSentence, isOut, whatHappensAt, whereabouts, when, type Place } from './copy'
import { useAskForUpdate, useIntentionAction } from './use-world'

type Intention = Schemas['Intention']

/** The API marks synthetic members so nobody mistakes them for people. */
const isTestMember = (value: unknown) => (value as { test_member?: boolean } | null)?.test_member === true

/** What the agent is doing now: who with, what is settled, and what the member can do about it. */
export function ActivitySheet({ world, intention, onClose, onShow, onWords }: { world: World; intention?: Intention; onClose: () => void; onShow: () => void; onWords: () => void }) {
  const { agent, activity } = world
  const { partner, checks = [] } = activity
  const ask = useAskForUpdate()
  const change = useIntentionAction()
  const toast = useToast()
  const { name } = agent
  const working = isOut(world) && activity.state !== 'returning'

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
        <div className="flex items-end gap-1">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} size={104} />
          {partner && <Avatar avatar={partner.avatar_id} accent={partner.accent} size={104} className="-scale-x-100" />}
          <p className="min-w-0 flex-1 pb-2 pl-3 leading-snug">{activity.text}</p>
        </div>
        {partner && isTestMember(partner) && <p className="flex flex-wrap items-center gap-2">{partner.name}’s owner is a <TestMemberBadge /></p>}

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

        <div className="grid gap-5">
          {working ? (
            <>
              <Button block busy={ask.isPending} busyLabel={`${name} is answering`} onClick={() => ask.mutate({ intentionId: activity.intention_id ?? null, objective: intention?.objective })} next={`Asks ${name} how it is going. The answer appears here and in your private conversation.`}>
                Ask for an update
              </Button>
              <ButtonLink block replace variant="secondary" href={activity.intention_id ? `/agent?intention=${activity.intention_id}` : '/agent'} next={`Opens your private conversation, where you can tell ${name} what to look for or avoid.`}>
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
              <ButtonLink block replace href="/agent" next="Opens your private conversation. Nobody else can read it.">Talk to {name}</ButtonLink>
              <ButtonLink block replace variant="secondary" href="/intentions" next={`Shows everything you have asked ${name} to look for.`}>See your intentions</ButtonLink>
            </>
          )}
          <Button block variant="quiet" onClick={onWords} next="Lists what happened, newest first.">Read what {name} has done</Button>
          <Button block variant="quiet" onClick={onShow} next="Closes this and moves the map.">Show {name} on the map</Button>
        </div>
      </div>
    </Sheet>
  )
}

/** What a place is for, whether the agent is there, and what each action starts. */
export function DistrictSheet({ place, places, world, datingOn, onClose, onShow }: { place: Place; places: readonly Place[]; world: World; datingOn: boolean; onClose: () => void; onShow: () => void }) {
  const { agent, activity } = world
  const { name } = agent
  const here = whereabouts(world)
  const elsewhere = places.find((item) => item.id === here)
  const datingOff = place.id === 'garden' && !datingOn
  return (
    <Sheet open onClose={onClose} title={place.name}>
      <div className="space-y-6">
        <div>
          <p className="font-bold text-clay-600">{place.purpose}</p>
          <p className="mt-1.5">{whatHappensAt(place, name)}</p>
        </div>
        <div className="flex items-center gap-4 rounded-lg bg-paper px-4 py-3.5 shadow-clay">
          <Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={56} />
          <p className="min-w-0 leading-snug">
            {here === place.id ? activity.text : `${name} is not here now. ${name} is at ${elsewhere ? inSentence(elsewhere) : 'another place'}.`}
          </p>
        </div>
        <div className="grid gap-5">
          {place.id === 'home' ? (
            <>
              <ButtonLink block replace href="/agent" next="Opens your private conversation. Nobody else can read it.">Talk to {name}</ButtonLink>
              <ButtonLink block replace variant="secondary" href="/intentions" next={`Shows everything you have asked ${name} to look for.`}>See your intentions</ButtonLink>
            </>
          ) : datingOff ? (
            <ButtonLink block replace href="/settings" next="Dating is off. Opens your settings, where you can turn it on. Nothing changes until you do.">Open settings</ButtonLink>
          ) : (
            <ButtonLink block replace href={`/agent?district=${place.id}`} next={`Opens your private conversation. ${name} starts looking only after you confirm the request.`}>
              Ask {name} to look here
            </ButtonLink>
          )}
          <Button block variant="quiet" onClick={onShow} next="Closes this and moves the map.">Show {name} on the map</Button>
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
            {isTestMember(look) && <TestMemberBadge className="mb-2" />}
            <p>You are connected with the person {look.name} belongs to, so {look.name} appears in your World.</p>
          </div>
        </div>
        <p className="text-bark">Where {look.name} stands says nothing about what {look.name} is doing. Only its owner can see that, just as only you can see what {agentName} is doing.</p>
        <ButtonLink block replace href="/chats" next="Opens the list of people you can write to.">Go to your chats</ButtonLink>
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
          {activity.partner && <p className="mt-1">{activityTitle(world)}.</p>}
        </section>
        <section>
          <h3 className="font-bold">Who else is on your map</h3>
          <p className="mt-1">
            {neighbours.length ? `${neighbours.map((item) => item.look.name).join(', ')}. They belong to people you are connected with.` : 'Nobody yet. Agents of people you connect with will appear here.'}
          </p>
          {totals.exploring_now !== null && <p className="mt-1">{totals.exploring_now} agents went out in the whole World in the last day.</p>}
        </section>
        <section>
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
