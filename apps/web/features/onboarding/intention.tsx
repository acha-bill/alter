'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, cx, ErrorState, Loading, Segmented, Skeleton, TextArea } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import type { IntentionInput } from '@/features/agent/draft-summary'
import { ApproachSummary } from '@/features/intentions/approach-editor'
import { needsReview } from '@/features/intentions/approach'
import { SaveProblem } from '@/features/agent/look-panels'
import { startIntention } from '@/features/agent/start-intention'
import { sentence } from '@/features/memories/copy'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { saveGoal } from './goal'
import { AgentStage, GuideStage } from './agent-stage'
import { finishStep, useFlow } from './flow'
import { Frame } from './frame'
import { describePlan, districtName } from './plan'
import { openings } from './basics'

type Question = Schemas['ParsedIntention']['question']
export type Draft = {
  part: 'skip' | 'choose' | 'describe' | 'review'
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
export function editable({ category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, priority, recurrence, autonomy, expires_at, personality_id, match_questions }: IntentionInput): IntentionInput {
  return { category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, priority, recurrence, autonomy, expires_at, personality_id, match_questions }
}

export function FirstIntention({ catalog, onStarted, clarify = false }: { catalog: Catalog; onStarted: (started: Started) => void; clarify?: boolean }) {
  const { me, go, goal: held, writeGoal: setDraft } = useFlow()
  const { data: agent } = useAgent()
  const client = useQueryClient()
  const list = useQuery({ queryKey: [...keys.intentions, 'onboarding'], queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })) })
  const [editing, setEditing] = useState(false)
  const [, clearVoice] = useDraft<unknown>(`${me.id}.voice`)
  const name = agent?.name ?? 'Pip'
  // A search saved on another device, or before a reload, is picked up again.
  const saved = list.data?.items.find(({ status }) => status === 'draft')
  const running = list.data?.items.find(({ status }) => status === 'active' || status === 'needs_input' || status === 'paused')
  const state: Draft = held ?? (saved ? { part: 'review', text: '', draft: editable(saved), id: saved.id, understood: true } : { part: clarify ? 'choose' : 'skip', text: '' })
  const category = catalog.categories.find(({ id }) => id === (state.draft?.category ?? state.category))

  const parse = useMutation({
    mutationFn: async (text: string) => {
      const preset = state.category ?? openings.find(([, idea]) => idea === text)?.[2]
      // A refinement only needs the goal and ordinary search details.
      const draft = state.part === 'review' ? { ...state.draft, match_questions: undefined } : preset ? { category: preset } : undefined
      return call(api.POST('/v1/intentions/parse', { body: { text, ...(draft && { draft }) } }))
    },
    onSuccess: ({ draft, question, understood }) => {
      setEditing(!understood)
      const previous = state.draft
      const next = previous && previous.category === draft.category
        ? { ...draft, personality_id: previous.personality_id, match_questions: previous.match_questions, priority: previous.priority }
        : draft
      setDraft({ ...state, part: 'review', draft: next, question, understood })
      if (!clarify && previous?.category !== draft.category) go('criteria')
    },
  })
  const done = async (started: Started) => {
    await finishStep('intention', !started.objective)
    clearVoice(null)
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
  const Stage = clarify ? GuideStage : AgentStage
  const stage = <Stage says={state.part === 'review' && category ? planIntro : 'Who would you like me to look for on the map?'} />
  if (list.isError && !list.data) return <Frame title="Your first search" stage={stage}><ErrorState error={list.error} onRetry={() => void list.refetch()} /></Frame>
  if (!list.data || (!clarify && !agent)) return <Frame title="Your first search" stage={stage}><Loading label="Loading" className="space-y-3"><Skeleton className="h-28" /><Skeleton className="h-28" /></Loading></Frame>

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
        <Button variant="secondary" onClick={() => go('welcome')}>Choose a goal now</Button>
        <Button variant="quiet" onClick={() => go('privacy')}>Change what I share</Button>
      </div>
    </Frame>
  )

  if (state.part !== 'review') {
    const back = () => { parse.reset(); go('about') }
    const submit = () => parse.mutate(state.text.trim())
    return (
      <form noValidate onSubmit={(event) => { event.preventDefault(); if (state.text.trim()) submit() }}>
        <Frame
          part="describe" inlineFooter title={`What should ${name} look for first?`} stage={stage} onBack={back}
          intro={category?.sensitive ? 'I’ll only look for people with an active relationship intention.' : undefined}
          footer={
            <div className="space-y-3">
              <SaveProblem message={parse.error ? errorMessage(parse.error) : undefined} />
              <Button type="submit" size="lg" block busy={parse.isPending} busyLabel={`${name} is reading`} disabled={!state.text.trim()}>Find matching questions</Button>
            </div>
          }
        >
          <TextArea label={`What should ${name} look for?`} rows={4} maxLength={1000} value={state.text} placeholder={category?.examples[0] ?? openings[0][1]} onChange={(event) => setDraft({ ...state, text: event.target.value })} />
          <h2 className="mt-7 mb-3 font-bold">Or start from one of these</h2>
          <ul className="grid gap-2.5">
            {(category ? category.examples : openings.map(([, text]) => text)).map((example) => (
              <li key={example}>
                <button type="button" aria-label={`Use this example: ${example}`} onClick={() => setDraft({ ...state, text: example })} className={cx('min-h-13 w-full rounded-lg px-4.5 py-3 text-left leading-snug ring-1', state.text === example ? 'bg-moss-100 ring-moss-600' : 'bg-paper ring-ink/12 hover:bg-white')}>{example}</button>
              </li>
            ))}
          </ul>
        </Frame>
      </form>
    )
  }

  const { draft = {}, question, understood } = state
  const complete = Boolean(draft.category && draft.objective)
  const invalid = needsReview(draft)
  const needsCity = complete && !me.has_location && !draft.remote_ok
  return (
    <Frame
      part="review" inlineFooter title={complete ? 'Here’s my plan' : 'One more thing'} stage={stage}
      onBack={complete ? undefined : () => go('welcome')}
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
          <ApproachSummary value={draft} />
          <Segmented label="Priority for this search" value={String(draft.priority ?? 2)}
            onChange={value => setDraft({ ...state, draft: { ...draft, priority: Number(value) } })}
            options={[{ value: '1', label: 'Low' }, { value: '2', label: 'Normal' }, { value: '3', label: 'High' }]} />
          <div className="flex flex-wrap gap-2">
            <Button variant="secondary" onClick={() => go('criteria', true)}>Edit match questions</Button>
            <Button variant="secondary" onClick={() => go('voice', true)}>Edit personality</Button>
          </div>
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
function Ask({ question, busy, optional, onAnswer }: { question: NonNullable<Question>; busy: boolean; optional: boolean; onAnswer: (value: string) => void }) {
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
