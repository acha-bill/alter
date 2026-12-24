'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, cx, ErrorState, Loading, Segmented, Skeleton, TextArea } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import type { IntentionInput } from '@/features/agent/draft-summary'
import { ApproachSummary } from '@/features/intentions/approach-editor'
import { needsReview } from '@/features/intentions/approach'
import { SaveProblem } from '@/features/agent/look-panels'
import { startIntention } from '@/features/agent/start-intention'
import { sentence } from '@/features/memories/copy'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { parseGoal, saveGoal } from './goal'
import { AgentStage } from './agent-stage'
import { finishStep, useFlow } from './flow'
import { Frame } from './frame'
import { describePlan, districtName } from './plan'

type Question = Schemas['ParsedIntention']['question']
export type Draft = {
  part: 'skip' | 'describe' | 'review'
  category?: string
  text: string
  draft?: IntentionInput
  question?: Question
  understood?: boolean
  /** Set once the search exists on the server, so a retry never makes a second one. */
  id?: string
}
export type Started = { objective: string; district?: string }

/** Only what the member's words decide. The rest of a saved search is bookkeeping. */
export function editable({ category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, priority, recurrence, autonomy, expires_at, match_questions }: IntentionInput): IntentionInput {
  return { category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, priority, recurrence, autonomy, expires_at, match_questions }
}

export function FirstIntention({ catalog, onStarted }: { catalog: Catalog; onStarted: (started: Started) => void }) {
  const { me, go, goal: held, writeGoal: setDraft } = useFlow()
  const { data: agent } = useAgent()
  const client = useQueryClient()
  const list = useQuery({ queryKey: [...keys.intentions, 'onboarding'], queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })) })
  const [editing, setEditing] = useState(false)
  const name = agent?.name ?? 'Pip'
  // A search saved on another device, or before a reload, is picked up again.
  const saved = list.data?.items.find(({ status }) => status === 'draft')
  const running = list.data?.items.find(({ status }) => status === 'active' || status === 'needs_input' || status === 'paused')
  const state: Draft = held ?? (saved ? { part: 'review', text: '', draft: editable(saved), id: saved.id, understood: true } : { part: 'skip', text: '' })
  const category = catalog.categories.find(({ id }) => id === (state.draft?.category ?? state.category))

  const parse = useMutation({
    mutationFn: (text: string) => parseGoal(state, text, true),
    onSuccess: next => {
      setEditing(!next.understood)
      setDraft(next)
      if (next.draft?.category !== state.draft?.category) go('criteria', true)
    },
  })
  const done = async (started: Started) => {
    await finishStep('intention', !started.objective)
    setDraft(null)
    onStarted(started)
  }
  const start = useMutation({
    mutationFn: async () => {
      if (state.part === 'skip') return done({ objective: '' })
      const saved = await saveGoal(state)
      setDraft(saved)
      const id = saved.id!
      const started = await startIntention(id)
      await done({ objective: started.objective ?? '', district: category?.district })
    },
    onError: () => void client.invalidateQueries({ queryKey: keys.intentions }),
  })
  const resume = useMutation({ mutationFn: () => done({ objective: running!.objective ?? '', district: catalog.categories.find(({ id }) => id === running!.category)?.district }) })

  const district = catalog.districts.find(({ id }) => id === category?.district)
  const planIntro = category?.sensitive
    ? 'I’ll look privately for someone who’s also seeking a relationship. How does this sound?'
    : `I’d head to ${districtName(district?.name)} first. How does this sound?`
  const stage = <AgentStage says={state.part === 'review' && category ? planIntro : 'Who would you like me to look for on the map?'} />
  if (list.isError && !list.data) return <Frame title="Your first search" stage={stage}><ErrorState error={list.error} onRetry={() => void list.refetch()} /></Frame>
  if (!list.data || !agent) return <Frame title="Your first search" stage={stage}><Loading label="Loading" className="space-y-3"><Skeleton className="h-28" /><Skeleton className="h-28" /></Loading></Frame>

  if (running) {
    return (
      <Frame
        part="running" title={`${name} already has something to look for`} stage={stage}
        footer={
          <div className="space-y-3">
            <SaveProblem message={resume.error ? errorMessage(resume.error) : undefined} />
            <Button size="lg" block busy={resume.isPending} busyLabel="One moment" onClick={() => resume.mutate()}>Finish and go to the World</Button>
          </div>
        }
      >
        <p className="text-lg">{describePlan(running, me.has_location ? me.area_label : '')}</p>
      </Frame>
    )
  }

  if (state.part === 'skip') return (
    <Frame title="Your agent is ready" inlineFooter stage={<AgentStage says="You can give me a goal whenever you’re ready." />}
      footer={<div className="space-y-3">
        <SaveProblem message={start.error ? errorMessage(start.error) : undefined} />
        <Button size="lg" block busy={start.isPending} busyLabel="Finishing" onClick={() => start.mutate()}>Finish without a search</Button>
      </div>}>
      <p>{name} won’t start a search yet. You can add your first intention in Discoveries.</p>
      <div className="mt-5 flex flex-wrap gap-2">
        <Button variant="secondary" onClick={() => go('criteria', true)}>Choose a goal now</Button>
        <Button variant="quiet" onClick={() => go('privacy')}>Change what I share</Button>
      </div>
    </Frame>
  )

  const { draft = {}, question, understood } = state
  const complete = Boolean(draft.category && draft.objective)
  const invalid = needsReview(draft, true)
  const needsCity = complete && !me.has_location && !draft.remote_ok
  return (
    <Frame
      part="review" inlineFooter title={complete ? 'Here’s my plan' : 'One more thing'} stage={stage}
      onBack={complete ? undefined : () => go('criteria', true)}
      footer={complete && !needsCity ? (
        <div className="space-y-3">
          {invalid && <SaveProblem message="Check your match questions before starting." />}
          <SaveProblem message={start.error ? errorMessage(start.error) : undefined} />
          <Button size="lg" block busy={start.isPending} busyLabel={`Sending ${name} out`} disabled={parse.isPending || invalid} onClick={() => start.mutate()}>Send {name} out</Button>
        </div>
      ) : undefined}
    >
      <div className="space-y-4">
        {complete && <p aria-live="polite" className="text-[1.1875rem] leading-relaxed text-ink">{describePlan(draft, me.has_location ? me.area_label : '')}</p>}
        {understood === false && <Banner tone="warning" title={complete ? 'That did not change the plan' : `${name} is not sure what you mean yet`}>{complete ? 'Say it another way, or tap one of the answers.' : 'Answer the question, or go back and say it another way.'}</Banner>}
        {parse.error && <SaveProblem message={errorMessage(parse.error)} />}
        {needsCity && <section className="space-y-3 rounded-lg bg-paper p-5 shadow-clay">
          <h2 className="font-bold">Where should I look?</h2>
          <p>For nearby introductions I use city centres. If you prefer, I can look for people open to meeting online.</p>
          <Button block onClick={() => go('place')}>Choose my city</Button>
          <Button block variant="secondary" onClick={() => setDraft({ ...state, draft: { ...draft, remote_ok: true, max_distance_km: undefined } })}>Look online instead</Button>
        </section>}
        {complete && <section className="space-y-3">
          <ApproachSummary value={draft} onboarding />
          <Segmented label="Priority for this search" value={String(draft.priority ?? 2)}
            onChange={value => setDraft({ ...state, draft: { ...draft, priority: Number(value) } })}
            options={[{ value: '1', label: 'Low' }, { value: '2', label: 'Normal' }, { value: '3', label: 'High' }]} />
          <Button variant="secondary" onClick={() => go('criteria', true)}>Edit intent</Button>
        </section>}
        {complete && <div className="flex flex-wrap gap-x-2">
          <Button variant="secondary" aria-expanded={editing} onClick={() => setEditing(!editing)}>{editing ? 'Close changes' : 'Change the plan'}</Button>
          <Button variant="quiet" onClick={() => go('privacy')}>Change what I share</Button>
        </div>}
        {question && (!complete || editing) && <Ask key={question.text} question={question} busy={parse.isPending} optional={complete} onAnswer={(value) => parse.mutate(value)} />}
        {complete && editing && <Refine key={draft.description} name={name} busy={parse.isPending} onChange={(value) => parse.mutate(value)} />}
      </div>
    </Frame>
  )
}

/** One question at a time. Times can be combined; everything else is one tap. */
export function Ask({ question, busy, optional, onAnswer }: { question: NonNullable<Question>; busy: boolean; optional: boolean; onAnswer: (value: string) => void }) {
  const [picked, setPicked] = useState<string[]>([])
  const several = question.field === 'availability'
  const choices = question.choices.filter(({ value }, index, all) => all.findIndex((other) => other.value === value) === index)
  return (
    <section aria-label="A question from your agent" aria-busy={busy} className={cx('rounded-lg bg-sea-100 px-5 py-5', busy && 'opacity-70')}>
      {several ? (
        <>
          <ChoiceGroup multiple layout="wrap" legend={question.text} hint={optional ? 'Optional' : undefined} value={picked} onChange={setPicked} options={choices} />
          <Button variant="secondary" className="mt-4" busy={busy} busyLabel="Updating the plan" disabled={!picked.length} onClick={() => onAnswer(sentence(picked))}>Add these times to the plan</Button>
        </>
      ) : (
        <>
          <h2 className="font-bold">{question.text}</h2>
          {optional && <p className="mt-1 text-[0.9375rem] text-sea-900">Optional</p>}
          <div className="mt-3 flex flex-wrap gap-2.5">
            {choices.map(({ label, value }) => <Button key={value} variant="secondary" disabled={busy} onClick={() => onAnswer(value)}>{label}</Button>)}
          </div>
        </>
      )}
    </section>
  )
}

function Refine({ name, busy, onChange }: { name: string; busy: boolean; onChange: (text: string) => void }) {
  const [text, setText] = useState('')
  return (
    <section>
      <TextArea label="Change something" hint={`Tell ${name} in your own words, such as “only at weekends” or “within 10 km”.`} optional rows={2} maxLength={500} value={text} onChange={(event) => setText(event.target.value)} />
      <Button variant="secondary" className="mt-3" busy={busy} busyLabel="Updating the plan" disabled={!text.trim()} onClick={() => onChange(text.trim())}>Update the plan</Button>
    </section>
  )
}
