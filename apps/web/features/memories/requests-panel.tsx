'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { Button, ConfirmAction, EmptyState, ErrorState, Loading, Skeleton, TextArea } from '@/components'
import type { Agent } from '@/features/agent/data'
import { SaveProblem } from '@/features/agent/look-panels'
import { PersonName, PersonPicture } from '@/features/connections/person'
import { AnswerField } from '@/features/intentions/answer-field'
import { answersFor } from '@/features/intentions/approach'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'

type Request = Schemas['DisclosureRequest']

export const useRequests = () => useQuery({ queryKey: [...keys.disclosure, 'requests'], queryFn: ({ signal }) => call(api.GET('/v1/disclosure/requests', { signal })) })

const day = (iso: string) => new Intl.DateTimeFormat('en-GB', { weekday: 'long', day: 'numeric', month: 'long' }).format(new Date(iso))
const outcomes = { pending: '', approved: 'You said yes', denied: 'You said no', expired: 'It ran out. Nothing was shared.', revoked: 'You took your yes back. Nothing was shared.' }

export function RequestsPanel({ agent }: { agent: Agent }) {
  const requests = useRequests()
  const panel = useRef<HTMLDivElement>(null)
  // The card that was just answered goes away and takes the focus with it, so the list gets it.
  const open = requests.data?.items.filter(({ state }) => state === 'pending').length ?? 0
  const before = useRef(open)
  useEffect(() => {
    if (open < before.current && (!document.activeElement || document.activeElement === document.body)) panel.current?.focus()
    before.current = open
  }, [open])
  if (requests.isError && !requests.data) return <ErrorState title="Your requests did not load" error={requests.error} onRetry={() => void requests.refetch()} />
  if (!requests.data) return <Loading label="Loading requests" className="mx-auto max-w-2xl px-5 sm:px-8"><Skeleton className="h-72" /></Loading>
  const waiting = requests.data.items.filter(({ state }) => state === 'pending')
  const settled = requests.data.items.filter(({ state }) => state !== 'pending')
  return (
    <div ref={panel} tabIndex={-1} role="group" aria-label="Requests" className="mx-auto max-w-2xl scroll-mt-24 px-5 pb-10 outline-none sm:px-8">
      {waiting.length ? (
        <>
          <h2 className="display text-[1.75rem]">Waiting for your answer</h2>
          <p className="mt-1.5 mb-5 text-bark">{waiting.every(({ kind }) => kind === 'match') ? 'Other agents would like to know this before an introduction. You can skip any question.' : 'Nothing is shared unless you say yes.'}</p>
          <ul className="space-y-5">{waiting.map((request) => request.kind === 'match' ? <MatchQuestion key={request.id} request={request} agent={agent} /> : <Pending key={request.id} request={request} agent={agent} />)}</ul>
        </>
      ) : (
        <EmptyState title="Nothing needs your answer">When another agent has a question for you, it appears here. You choose whether to answer.</EmptyState>
      )}
      {settled.length > 0 && (
        <section className="mt-11">
          <h2 className="display text-[1.5rem]">Answered before</h2>
          <ul className="mt-3 divide-y divide-dashed divide-ink/20">{settled.map((request) => request.kind === 'match' ? <SettledMatch key={request.id} request={request} /> : <Settled key={request.id} request={request} />)}</ul>
        </section>
      )}
    </div>
  )
}

function useDecision(id: string) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: (body: { decision: 'approve' | 'deny' | 'revoke'; answer?: string }) => call(api.POST('/v1/disclosure/requests/{id}', { params: { path: { id } }, body })),
    // Also after a refusal: it may have run out, or been answered on another device.
    onSettled: () => Promise.all([client.invalidateQueries({ queryKey: keys.disclosure }), client.invalidateQueries({ queryKey: keys.me })]),
  })
}

function Pending({ request, agent }: { request: Request; agent: Agent }) {
  const { recipient, fact } = request
  const [own, setOwn] = useState<string | null>(fact ? null : '')
  const decide = useDecision(request.id)
  const theirs = `${recipient.first_name}’s agent`
  const words = own === null ? fact : own.trim()
  return (
    <li className="rounded-lg bg-paper p-5 shadow-lift ring-1 ring-ink/8 sm:p-6">
      <div className="flex items-center gap-3.5">
        <PersonPicture person={recipient} size={56} />
        <div className="min-w-0 leading-snug"><PersonName person={recipient} /><p className="text-bark">{theirs} asks {agent.name}</p></div>
      </div>
      <p className="display mt-4 text-[1.375rem]">{request.question}</p>
      <dl className="mt-4 space-y-3 leading-snug">
        <div><dt className="font-bold">Why it asks</dt><dd>{request.purpose}</dd></div>
        {own === null && <div className="rounded-md bg-ochre-100 px-4 py-3"><dt className="font-bold">Exactly what would be shared</dt><dd className="mt-0.5">“{fact}”</dd></div>}
        <div><dt className="font-bold">Who hears it</dt><dd>Only {recipient.first_name} and {theirs}, and only for this. Anyone else has to ask you again.</dd></div>
        <div><dt className="font-bold">How long</dt><dd>You can answer until {day(request.expires_at)}. A yes that has not been used after 7 days runs out. Once shared, it cannot be taken back.</dd></div>
      </dl>
      {own !== null && <TextArea className="mt-4" label={fact ? 'Share these words instead' : 'Your answer'} hint="This is sent word for word. Leave out addresses and contact details." rows={2} maxLength={500} value={own} onChange={(event) => setOwn(event.target.value)} />}
      <div className="mt-5 space-y-3">
        {decide.error && <SaveProblem message={errorMessage(decide.error)} />}
        <div className="flex flex-wrap gap-2.5">
          <Button disabled={!words} busy={decide.isPending && decide.variables.decision === 'approve'} busyLabel="Saving" onClick={() => decide.mutate({ decision: 'approve', ...(own !== null && { answer: own.trim() }) })}>Yes, share this with {theirs}</Button>
          <Button variant="secondary" busy={decide.isPending && decide.variables.decision === 'deny'} busyLabel="Saving" onClick={() => decide.mutate({ decision: 'deny' })}>No, don’t share</Button>
          {fact && <Button variant="quiet" onClick={() => setOwn(own === null ? fact : null)}>{own === null ? 'Change the words first' : 'Use the original words'}</Button>}
        </div>
        <p className="text-[0.9375rem] leading-snug text-bark">If you say no, {theirs} hears only that you would rather not say.</p>
      </div>
    </li>
  )
}

/** A question from someone's goal. The answer is only compared, so the words say that nobody else reads it. */
function MatchQuestion({ request, agent }: { request: Request; agent: Agent }) {
  const { recipient, question } = request
  const [answer, setAnswer] = useState('')
  const decide = useDecision(request.id)
  const name = recipient.first_name
  return (
    <li className="space-y-4 rounded-lg bg-paper p-5 shadow-lift ring-1 ring-ink/8 sm:p-6">
      <div className="flex items-center gap-3.5">
        <PersonPicture person={recipient} size={56} />
        <div className="min-w-0 leading-snug"><PersonName person={recipient} /><p className="text-bark">{name}’s agent asks {agent.name}</p></div>
      </div>
      <AnswerField legend={question} options={answersFor(question)} value={answer} onChange={setAnswer}
        hint={`${name} doesn’t see your answer. I use it to check who fits you in goals of this kind, for 30 days or until you take it back.`} />
      {decide.error && <SaveProblem message={errorMessage(decide.error)} />}
      <div className="flex flex-wrap gap-2.5">
        <Button disabled={!answer.trim()} busy={decide.isPending && decide.variables.decision === 'approve'} busyLabel="Saving" onClick={() => decide.mutate({ decision: 'approve', answer: answer.trim() })}>Save private answer</Button>
        <Button variant="secondary" busy={decide.isPending && decide.variables.decision === 'deny'} busyLabel="Saving" onClick={() => decide.mutate({ decision: 'deny' })}>Skip this question</Button>
      </div>
      <p className="text-[0.9375rem] leading-snug text-bark">If you skip it, {name} isn’t told. I may not be able to introduce you to each other.</p>
    </li>
  )
}

function SettledMatch({ request }: { request: Request }) {
  const { fact, question, recipient, state } = request
  const decide = useDecision(request.id)
  return (
    <li className="py-4 leading-snug">
      <p className="font-bold">{question}</p>
      <p className="mt-1 text-bark">{recipient.first_name}’s agent. {state === 'approved' ? `You answered “${fact}”. ${recipient.first_name} doesn’t see it.`
        : state === 'denied' ? 'You skipped this question.'
          : !fact ? 'Your answer is no longer needed.' : state === 'revoked' ? 'You took your answer back.' : 'Your answer ran out, so I no longer use it.'}</p>
      {state === 'approved' && <div className="mt-3">
        <ConfirmAction trigger={(open) => <Button variant="secondary" onClick={open}>Take back my answer</Button>}
          title="Take back your answer?" consequence="I stop using it to check who fits you. Introductions you already have stay as they are."
          confirmLabel="Take it back" cancelLabel="Leave it"
          onConfirm={async () => { await decide.mutateAsync({ decision: 'revoke' }) }} />
      </div>}
    </li>
  )
}

function Settled({ request }: { request: Request }) {
  const decide = useDecision(request.id)
  const theirs = `${request.recipient.first_name}’s agent`
  const used = isApiError(decide.error) && decide.error.code === 'already_shared'
  return (
    <li className="py-4 leading-snug">
      <p className="font-bold">{request.question}</p>
      <p className="mt-1 text-bark">{theirs}. {outcomes[request.state]}{request.state === 'approved' && request.fact ? `: “${request.fact}”` : ''}</p>
      {request.state === 'approved' && (used ? <p className="mt-2 font-bold">This has already been shared, so it cannot be taken back.</p> : (
        <div className="mt-3">
          <ConfirmAction
            trigger={(open) => <Button variant="secondary" onClick={open}>Take back my yes</Button>}
            title="Take back your yes?"
            consequence={`If ${theirs} has not heard it yet, it never will. If it has, this changes nothing and we tell you so.`}
            confirmLabel="Take it back" cancelLabel="Leave it"
            onConfirm={async () => { await decide.mutateAsync({ decision: 'revoke' }).catch((error: unknown) => { if (!isApiError(error) || error.code !== 'already_shared') throw error }) }}
          />
        </div>
      ))}
    </li>
  )
}
