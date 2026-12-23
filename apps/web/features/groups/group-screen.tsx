'use client'

import Link from 'next/link'
import { useState, type ReactNode } from 'react'
import { Banner, Button, ButtonLink, ConfirmAction, EmptyState, ErrorState, Icon, Loading, Sheet, Skeleton, useToast } from '@/components'
import { personFacts, PersonName, PersonPicture, type Person } from '@/features/connections/person'
import { useCategories, useConnections } from '@/features/connections/use-connections'
import { SafetySheet, type SafetyStep } from '@/features/safety'
import { api, call } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { useQuery } from '@tanstack/react-query'
import { cadenceLine, joinedCount, missing, placesLeft, TO_START, type Group } from './group'
import { PickPeople } from './pick-people'
import { Seats } from './seats'
import { useGroup, useGroupAction, useInvite } from './use-groups'

export function GroupScreen({ id }: { id: string }) {
  const group = useGroup(id)
  const [safety, setSafety] = useState<{ person: Person; owner: boolean; step?: SafetyStep }>()
  const missingGroup = isApiError(group.error) && group.error.status === 404
  return (
    <div className="mx-auto w-full max-w-5xl px-5 pb-14 sm:px-8">
      <Link href="/chats?view=groups" className="safe-top -ml-1 inline-flex min-h-11 items-center gap-1.5 font-bold"><Icon name="back" size={20} />Your groups</Link>
      {missingGroup ? <Gone /> : group.data ? <View group={group.data} onSafety={(person) => setSafety({ person, owner: group.data.is_owner, step: 'menu' })} />
        : group.isError ? <ErrorState error={group.error} onRetry={() => void group.refetch()} />
          : <Loading label="Loading the group" className="space-y-4 pt-6"><Skeleton className="h-12 w-2/3" /><Skeleton className="h-72" /></Loading>}
      {/* Outside the group, because blocking someone can end the member's own access to it. */}
      {safety && (
        <SafetySheet
          step={safety.step}
          onClose={() => setSafety({ ...safety, step: undefined })}
          name={safety.person.first_name}
          subject={{ kind: 'group', id, profile_id: safety.person.id }}
          blockAlso={safety.owner ? `${safety.person.first_name} is removed from this group, because you run it.` : 'You leave this group and lose its chat, because you do not run it.'}
        />
      )}
    </div>
  )
}

const Gone = () => (
  <EmptyState title="This group is not here" action={<ButtonLink href="/chats?view=groups" variant="secondary">Go to your groups</ButtonLink>}>
    It ended, your invitation ran out, or you are no longer part of it.
  </EmptyState>
)

/** The member as others see them, for their own seat. */
function useMyself(): Person | null {
  const { data: me } = useMe()
  const { data: agent } = useQuery({ queryKey: [...keys.agent], queryFn: ({ signal }) => call(api.GET('/v1/agent', { signal })) })
  if (!me || !agent) return null
  return { id: me.id, first_name: me.first_name, photo_url: me.photo_url, verified: me.email_verified, test_member: me.test_member, agent: { name: agent.name, avatar_id: agent.avatar_id, accent: agent.accent } } as Person
}

function View({ group, onSafety }: { group: Group; onSafety: (person: Person) => void }) {
  const me = useMyself()
  const { label } = useCategories()
  const act = useGroupAction(group.id)
  const toast = useToast()
  const [inviting, setInviting] = useState(false)
  const left = group.my_state === 'left' || group.my_state === 'removed' || group.my_state === 'declined'
  const closed = group.state === 'closed'
  const joined = group.my_state === 'joined'

  if (left) {
    return (
      <EmptyState title={group.my_state === 'declined' ? 'You said no to this group' : 'You are not in this group'} action={<ButtonLink href="/chats?view=groups" variant="secondary">Go to your groups</ButtonLink>}>
        {group.my_state === 'declined' ? 'Nobody is told that you said no.' : `You no longer have access to “${group.name}” or its chat.`}
      </EmptyState>
    )
  }

  return (
    <div className="grid gap-x-14 gap-y-8 pt-3 lg:grid-cols-[1fr_20rem]">
      <header className="lg:col-start-1">
        <h1 className="display text-[2.25rem] leading-[1.05] [overflow-wrap:anywhere] sm:text-[3rem]">{group.name}</h1>
        <p className="mt-3 max-w-prose text-[1.125rem] whitespace-pre-line [overflow-wrap:anywhere]">{group.purpose}</p>
        <p className="mt-2 text-bark">{label(group.category)}. {cadenceLine(group.cadence)}.</p>
      </header>
      <div className="lg:col-start-2 lg:row-span-3 lg:row-start-1"><Seats group={group} me={me} /></div>

      <div className="space-y-9 lg:col-start-1">
        {closed ? (
          <Banner title="This group is closed" action={group.conversation_id && joined ? <ButtonLink href={`/chats/${group.conversation_id}`} variant="secondary">Read the old chat</ButtonLink> : undefined}>Nobody can write or join any more.</Banner>
        ) : group.my_state === 'invited' ? (
          <section className="rounded-lg bg-ochre-100 p-5 sm:p-6">
            <h2 className="display text-[1.5rem]">Would you like to join?</h2>
            {group.reason && <p className="mt-1.5">{group.reason}</p>}
            <p className="mt-1.5">{joinedCount(group) >= TO_START ? 'The chat is already open. You will see what is written after you join, not what came before.' : `The chat opens when ${TO_START} people have joined.`}</p>
            {act.isError && <Banner tone="problem" className="mt-4">{errorMessage(act.error)}</Banner>}
            <div className="mt-5 flex flex-wrap gap-3">
              <Button busy={act.isPending && act.variables === 'join'} busyLabel="Joining" disabled={act.isPending} onClick={() => act.mutate('join')}>Join the group</Button>
              <Button variant="secondary" busy={act.isPending && act.variables === 'decline'} busyLabel="Saying no" disabled={act.isPending} onClick={() => act.mutate('decline')}>No, thank you</Button>
            </div>
            <p className="mt-3.5 text-[0.9375rem] leading-snug">If you join, everyone in the group sees your first name, headline, area and agent. If you say no, nobody is told.</p>
          </section>
        ) : group.state === 'forming' ? (
          <section className="rounded-lg bg-moss-100 p-5 sm:p-6">
            <h2 className="display text-[1.5rem]">{missing(group) === 1 ? 'One more person' : `${missing(group)} more people`} and it starts</h2>
            <p className="mt-1.5">The group starts when {TO_START} people have joined.{group.conversation_id ? ' Until then you can keep writing in the chat.' : ' Then its chat opens for everyone at once, and you get a notification.'}</p>
            <Pending group={group} />
            {group.conversation_id && <ButtonLink href={`/chats/${group.conversation_id}`} variant="secondary" className="mt-4">Open the group chat</ButtonLink>}
          </section>
        ) : (
          <section>
            {group.conversation_id && <ButtonLink href={`/chats/${group.conversation_id}`} size="lg" icon="chats">Open the group chat</ButtonLink>}
            <Pending group={group} />
          </section>
        )}

        <section>
          <h2 className="display mb-3 text-[1.5rem]">{joined ? 'Who has joined' : 'Already in'}</h2>
          <ul className="space-y-3">
            {joined && me && (
              <li className="flex items-center gap-4 p-1"><PersonPicture person={me} size={52} /><p className="leading-snug"><strong>You</strong>{group.is_owner && <span className="block text-[0.9375rem] text-bark">You run this group</span>}</p></li>
            )}
            {group.members.map((person) => (
              <li key={person.id} className="flex items-center gap-4 p-1">
                <PersonPicture person={person} size={52} />
                <div className="min-w-0 flex-1 leading-snug">
                  <PersonName person={person} />
                  {person.headline && <p className="text-[0.9375rem]">{person.headline}</p>}
                  <p className="text-[0.9375rem] text-bark">{personFacts(person).join(' · ')}</p>
                </div>
                <button type="button" onClick={() => onSafety(person)} className="link min-h-11 shrink-0 text-[0.9375rem]">Block or report<span className="sr-only"> {person.first_name}</span></button>
              </li>
            ))}
          </ul>
          {!group.members.length && joined && <p className="text-bark">Nobody else has joined yet.</p>}
        </section>

        {joined && !closed && (
          <section className="flex flex-wrap gap-3 border-t-2 border-dashed border-ink/12 pt-7">
            {group.is_owner && placesLeft(group) > 0 && <Button variant="secondary" icon="plus" onClick={() => setInviting(true)}>Invite people</Button>}
            {group.is_owner && placesLeft(group) === 0 && <p className="w-full text-bark">Every place is taken or offered to someone, so you cannot invite more people now.</p>}
            <ConfirmAction
              trigger={(open) => <Button variant="secondary" onClick={open}>Leave the group</Button>}
              title={`Leave “${group.name}”?`}
              consequence={
                <ul className="list-disc space-y-1.5 pl-5 marker:text-clay-400">
                  <li>You lose the group chat at once, including everything already written in it.</li>
                  <li>What you wrote stays, without your name.</li>
                  {group.is_owner && <li>{group.members.length ? 'You run this group. The person who joined first after you takes over.' : 'You are the only one here, so the group closes.'}</li>}
                  <li>You can come back only if someone invites you again.</li>
                </ul>
              }
              confirmLabel="Leave the group"
              cancelLabel="Stay"
              danger
              errorMessage={errorMessage}
              onConfirm={async () => { await act.mutateAsync('leave'); toast({ message: `You left ${group.name}.` }) }}
            />
            {group.is_owner && (
              <ConfirmAction
                trigger={(open) => <Button variant="secondary" onClick={open}>Close it for everyone</Button>}
                title={`Close “${group.name}” for everyone?`}
                consequence={
                  <ul className="list-disc space-y-1.5 pl-5 marker:text-clay-400">
                    <li>Nobody can write in the chat or join any more. Members can still read it.</li>
                    <li>Plans that have not happened yet are cancelled.</li>
                    <li>A closed group cannot be opened again.</li>
                  </ul>
                }
                confirmLabel="Close the group"
                cancelLabel="Keep it open"
                danger
                errorMessage={errorMessage}
                onConfirm={async () => { await act.mutateAsync('close'); toast({ message: `${group.name} is closed.` }) }}
              />
            )}
          </section>
        )}
      </div>
      {inviting && <Invite group={group} onClose={() => setInviting(false)} />}
    </div>
  )
}

function Pending({ group }: { group: Group }) {
  const count = group.pending_count ?? 0
  if (!count) return null
  return <p className="mt-2 text-[0.9375rem] text-bark">{count} {count === 1 ? 'invited person has' : 'invited people have'} not joined. We do not say who, or whether they said no.</p>
}

function Invite({ group, onClose }: { group: Group; onClose: () => void }) {
  const connections = useConnections()
  const invite = useInvite(group.id)
  const toast = useToast()
  const [chosen, setChosen] = useState<string[]>([])
  const [error, setError] = useState<string>()
  const inside = new Set(group.members.map(({ id }) => id))
  const free = connections.data?.items.filter(({ person }) => !inside.has(person.id)) ?? []
  const places = Math.min(placesLeft(group), 11)

  function send() {
    if (!chosen.length) return setError('Choose at least one person.')
    invite.mutate(chosen, { onSuccess: () => { toast({ message: 'Invitations sent.', tone: 'done' }); onClose() } })
  }
  let body: ReactNode
  if (connections.isError) body = <ErrorState error={connections.error} onRetry={() => void connections.refetch()} />
  else if (!connections.data) body = <Loading label="Loading your people" />
  else if (!free.length) body = <p>Everyone you are connected to is already in this group.</p>
  else body = <PickPeople connections={free} value={chosen} onChange={(ids) => { setChosen(ids); setError(undefined) }} max={places} legend="Who would you like to invite?" hint={`Room for ${places} more. Someone you have already asked is not asked twice.`} error={error} />
  return (
    <Sheet
      open
      onClose={() => !invite.isPending && onClose()}
      title="Invite people"
      footer={free.length ? (
        <>
          {invite.isError && <Banner tone="problem" className="mb-3">{errorMessage(invite.error)}</Banner>}
          <Button block busy={invite.isPending} busyLabel="Sending" next="Each invitation lasts 14 days. You are not told who says no." onClick={send}>{chosen.length ? `Send ${chosen.length} ${chosen.length === 1 ? 'invitation' : 'invitations'}` : 'Send invitations'}</Button>
        </>
      ) : undefined}
    >
      {body}
    </Sheet>
  )
}
