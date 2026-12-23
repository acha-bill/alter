'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { notFound } from 'next/navigation'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, EmptyState, ErrorState, Loading, Page, Segmented, Skeleton, TextArea, useToast } from '@/components'
import { PersonName, PersonPicture } from '@/features/connections/person'
import { useNow } from '@/features/plans/use-now'
import { capital, whenLabel } from '@/features/plans/when'
import { reasonLabel } from '@/features/safety/reasons'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { useMe } from '@/lib/me'

type Report = Schemas['Report']
type State = Report['state']
type Action = 'review' | 'dismiss' | 'warn' | 'suspend' | 'reinstate'

const key = ['moderation'] as const
const states: { value: State; label: string; empty: string }[] = [
  { value: 'open', label: 'New', empty: 'No new reports.' },
  { value: 'reviewing', label: 'In review', empty: 'Nobody is looking into a report now.' },
  { value: 'actioned', label: 'Acted on', empty: 'No report has led to action yet.' },
  { value: 'dismissed', label: 'Dismissed', empty: 'No report has been dismissed.' },
]
export const did: Record<string, string> = { review: 'Started a review', dismiss: 'Dismissed the report', warn: 'Sent a warning', suspend: 'Suspended the account', reinstate: 'Lifted the suspension' }

/** What a moderator can still do, given where the report and the account stand. */
export function choicesFor(report: Report): { value: Action; label: string; description: string }[] {
  const name = report.subject?.first_name ?? 'This person'
  return [
    ...(report.state === 'open' ? [{ value: 'review' as const, label: 'Take it into review', description: 'Shows other moderators that someone is on it. The reported person is not told.' }] : []),
    ...(report.state === 'open' || report.state === 'reviewing' ? [{ value: 'dismiss' as const, label: 'Dismiss', description: 'No action. The report stays in the history. Nobody is told.' }] : []),
    ...(report.subject && !report.subject_suspended ? [
      { value: 'warn' as const, label: `Warn ${name}`, description: `${name} gets a safety notice about the community guidelines. It does not say who reported them.` },
      { value: 'suspend' as const, label: `Suspend ${name}`, description: `${name} is signed out everywhere, and disappears from chats, groups and searches until you lift it.` },
    ] : []),
    ...(report.subject && report.subject_suspended ? [{ value: 'reinstate' as const, label: 'Lift the suspension', description: `${name} can sign in and be found again.` }] : []),
  ]
}

/** Members see the ordinary not-found page. The API refuses them as well. */
export function ModerationScreen() {
  const me = useMe()
  if (me.data && me.data.role !== 'moderator') notFound()
  return <Page title="Reports" intro="Reports hold only what the reporter wrote. Chats are not attached, and you are not shown who reported.">{me.data ? <Queue /> : me.isError ? <ErrorState error={me.error} onRetry={() => void me.refetch()} /> : <Loading><Skeleton className="h-40" /></Loading>}</Page>
}

function Queue() {
  const [state, setState] = useState<State>('open')
  const reports = useQuery({ queryKey: [...key, state], queryFn: async ({ signal }) => (await call(api.GET('/v1/moderation/reports', { params: { query: { state } }, signal }))).items })
  return (
    <div className="space-y-6">
      <Segmented<State> label="Which reports" value={state} onChange={setState} options={states} />
      {reports.data ? (
        reports.data.length ? <ul className="space-y-5">{reports.data.map((report) => <li key={report.id}><Card report={report} /></li>)}</ul>
          : <EmptyState title={states.find(({ value }) => value === state)!.empty} />
      ) : reports.isError ? <ErrorState error={reports.error} onRetry={() => void reports.refetch()} /> : <Loading label="Loading reports"><Skeleton className="h-48" /></Loading>}
    </div>
  )
}

function Card({ report }: { report: Report }) {
  const client = useQueryClient()
  const now = useNow()
  const toast = useToast()
  const [deciding, setDeciding] = useState(false)
  const [action, setAction] = useState<Action | null>(null)
  const [note, setNote] = useState('')
  const [checked, setChecked] = useState(false)
  const send = useMutation({
    mutationFn: (body: { action: Action; note: string }) => call(api.POST('/v1/moderation/reports/{id}/actions', { params: { path: { id: report.id } }, body })),
    onSuccess: (_, body) => {
      toast({ message: `${did[body.action]}.`, tone: 'done' })
      setDeciding(false); setAction(null); setNote(''); setChecked(false)
      void client.invalidateQueries({ queryKey: key })
    },
  })
  const choices = choicesFor(report)
  const short = note.trim().length < 3
  const chosen = choices.find(({ value }) => value === action)
  const earlier = report.previous_reports ?? 0
  return (
    <article className="rounded-lg bg-paper p-5 shadow-clay ring-1 ring-ink/10 sm:p-6">
      <div className="flex items-center gap-4">
        {report.subject && <PersonPicture person={report.subject} size={52} />}
        <div className="min-w-0 leading-snug">
          {report.subject ? <h2 className="text-[1.125rem]"><PersonName person={report.subject} /></h2> : <h2 className="font-bold">Deleted account</h2>}
          <p className="text-[0.9375rem] text-bark">{capital(whenLabel(new Date(report.created_at), now))}.{report.subject && ' '}{!report.subject ? '' : earlier ? `${earlier} earlier ${earlier === 1 ? 'report' : 'reports'} about this person.` : 'First report about this person.'}</p>
          {report.subject_suspended && <p className="font-bold text-clay-700">Suspended now</p>}
        </div>
      </div>
      <h3 className="mt-5 font-bold">{reasonLabel(report.reason)}</h3>
      {report.details ? <blockquote className="mt-1.5 border-l-4 border-ochre-400 pl-4 whitespace-pre-wrap [overflow-wrap:anywhere]">{report.details}</blockquote> : <p className="mt-1 text-bark">The reporter did not add anything.</p>}
      {report.actions.length > 0 && (
        <div className="mt-5">
          <h3 className="font-bold">History</h3>
          <ol className="mt-2 space-y-3">
            {report.actions.map((entry, i) => (
              <li key={i} className="border-l-2 border-ink/15 pl-4 leading-snug"><strong>{did[entry.action] ?? entry.action}</strong><span className="block [overflow-wrap:anywhere]">{entry.note}</span><span className="block text-[0.9375rem] text-bark">{entry.moderator ? `${entry.moderator}, ` : ''}{whenLabel(new Date(entry.created_at), now)}</span></li>
            ))}
          </ol>
        </div>
      )}
      {!deciding && choices.length > 0 && <Button variant="secondary" className="mt-5" onClick={() => setDeciding(true)}>Decide what to do</Button>}
      {deciding && (
        <form
          noValidate
          className="mt-6 space-y-5 border-t-2 border-dashed border-ink/12 pt-5"
          onSubmit={(event) => { event.preventDefault(); setChecked(true); if (action && !short) send.mutate({ action, note: note.trim() }) }}
        >
          <ChoiceGroup legend="What should happen?" value={action} onChange={setAction} options={choices} error={checked && !action && 'Choose one.'} />
          <TextArea label="Your reason" hint="Kept in the history for other moderators. The reported person does not see it." maxLength={1000} rows={3} value={note} onChange={(event) => setNote(event.target.value)} error={checked && short && 'Write at least a few words.'} />
          {send.isError && <Banner tone="problem">{errorMessage(send.error)}</Banner>}
          <div className="flex flex-wrap gap-3">
            <Button type="submit" variant={action === 'suspend' ? 'danger' : 'primary'} busy={send.isPending} busyLabel="Saving">{chosen?.label ?? 'Confirm'}</Button>
            <Button variant="secondary" disabled={send.isPending} onClick={() => setDeciding(false)}>Not now</Button>
          </div>
        </form>
      )}
    </article>
  )
}
