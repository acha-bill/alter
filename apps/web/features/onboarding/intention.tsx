'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Banner, Button, ChoiceGroup, ConfirmAction, cx, ErrorState, Icon, Loading, Skeleton, TextArea } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { DraftSummary, type IntentionInput } from '@/features/agent/draft-summary'
import { SaveProblem } from '@/features/agent/look-panels'
import { startIntention } from '@/features/agent/start-intention'
import { sentence } from '@/features/memories/copy'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { AgentStage } from './agent-stage'
import { finishStep, useFlow, useKeepMe } from './flow'
import { Frame } from './frame'

type Question = Schemas['ParsedIntention']['question']
export type Draft = {
  part: 'choose' | 'describe' | 'review'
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
export function editable({ category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, priority, recurrence, autonomy, expires_at }: IntentionInput): IntentionInput {
  return { category, objective, description, mode, group_size, topics, level, remote_ok, max_distance_km, availability, requirements, preferences, exclusions, priority, recurrence, autonomy, expires_at }
}

export function FirstIntention({ catalog, onStarted }: { catalog: Catalog; onStarted: (started: Started) => void }) {
  const { me, go } = useFlow()
  const { data: agent } = useAgent()
  const client = useQueryClient()
  const list = useQuery({ queryKey: [...keys.intentions, 'onboarding'], queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })) })
  const [held, setDraft] = useDraft<Draft>(`${me.id}.intention`)
  const name = agent?.name ?? 'your agent'
  // A search saved on another device, or before a reload, is picked up again.
  const saved = list.data?.items.find(({ status }) => status === 'draft')
  const running = list.data?.items.find(({ status }) => status === 'active' || status === 'needs_input' || status === 'paused')
  const state: Draft = held ?? (saved ? { part: 'review', text: '', draft: editable(saved), id: saved.id, understood: true } : { part: 'choose', text: '' })
  const category = catalog.categories.find(({ id }) => id === (state.draft?.category ?? state.category))
  const datingOff = Boolean(category?.sensitive) && !me.dating_opt_in

  const parse = useMutation({
    mutationFn: async (text: string) => {
      const draft = state.part === 'review' ? state.draft : state.category ? { category: state.category } : undefined
      return call(api.POST('/v1/intentions/parse', { body: { text, ...(draft && { draft }) } }))
    },
    onSuccess: ({ draft, question, understood }) => setDraft({ ...state, part: 'review', draft, question, understood }),
  })
  const done = async (started: Started) => {
    await finishStep('intention')
    setDraft(null)
    onStarted(started)
  }
  const start = useMutation({
    mutationFn: async () => {
      const body = state.draft!
      let id = state.id
      if (id) await call(api.PATCH('/v1/intentions/{id}', { params: { path: { id } }, body })).catch((error: unknown) => {
        // Already started by the try before this one.
        if (!isApiError(error) || error.status !== 409) throw error
      })
      else {
        id = (await call(api.POST('/v1/intentions', { body }))).id
        setDraft({ ...state, id })
      }
      const started = await startIntention(id)
      await done({ objective: started.objective ?? '', district: category?.district })
    },
    onError: () => void client.invalidateQueries({ queryKey: keys.intentions }),
  })
  const resume = useMutation({ mutationFn: () => done({ objective: running!.objective ?? '', district: catalog.categories.find(({ id }) => id === running!.category)?.district }) })

  const stage = <AgentStage says={state.part === 'review' ? 'Is this right? I wait for your yes.' : 'What shall I look for first?'} />
  if (list.isError && !list.data) return <Frame title="Your first search" stage={stage}><ErrorState error={list.error} onRetry={() => void list.refetch()} /></Frame>
  if (!list.data || !agent) return <Frame title="Your first search" stage={stage}><Loading label="Loading" className="space-y-3"><Skeleton className="h-28" /><Skeleton className="h-28" /></Loading></Frame>

  if (running) {
    return (
      <Frame
        part="running" title={`${name} already has something to look for`} stage={stage}
        footer={
          <div className="space-y-3">
            <SaveProblem message={resume.error ? errorMessage(resume.error) : undefined} />
            <Button size="lg" block busy={resume.isPending} busyLabel="One moment" next={`Finishes setting up. ${name} goes on looking.`} onClick={() => resume.mutate()}>Finish and go to the World</Button>
          </div>
        }
      >
        <DraftSummary draft={editable(running)} category={catalog.categories.find(({ id }) => id === running.category)?.label} />
      </Frame>
    )
  }

  if (state.part === 'choose') {
    return (
      <Frame part="choose" title={`What should ${name} look for first?`} intro="Tap the closest one. You describe it in your own words next, and nothing starts until you confirm." stage={stage}>
        <Button variant="secondary" block className="mb-7" onClick={() => setDraft({ part: 'describe', text: state.text })}>Write it without choosing a kind</Button>
        <ul className="grid gap-3 sm:grid-cols-2">
          {catalog.categories.filter(({ sensitive }) => !sensitive || me.dating_opt_in).map(({ id, label, description, sensitive }) => (
            <li key={id} className="flex">
              <button
                type="button"
                onClick={() => setDraft({ part: 'describe', category: id, text: '' })}
                className="flex min-h-18 w-full flex-col justify-center rounded-lg bg-paper px-5 py-3.5 text-left leading-snug shadow-clay ring-1 ring-ink/12 transition-[transform,background-color] duration-200 ease-settle hover:bg-white active:scale-[0.985]"
              >
                <span className="flex items-center gap-2 font-bold">
                  {label}
                  {sensitive && !me.dating_opt_in && <span className="flex items-center gap-1 rounded-full bg-oat px-2.5 py-0.5 text-[0.8125rem]"><Icon name="lock" size={14} />Off until you turn it on</span>}
                </span>
                <span className="mt-0.5 text-[0.9375rem] text-bark">{description}</span>
              </button>
            </li>
          ))}
        </ul>
      </Frame>
    )
  }

  if (state.part === 'describe') {
    const back = () => { parse.reset(); setDraft({ part: 'choose', text: state.text }) }
    if (category && datingOff) return <DatingGate stage={stage} notice={category.notice ?? category.description} onBack={back} />
    const submit = () => parse.mutate(state.text.trim())
    return (
      <form noValidate onSubmit={(event) => { event.preventDefault(); if (state.text.trim()) submit() }}>
        <Frame
          part="describe" title={category ? category.label : 'In your own words'} stage={stage} onBack={back}
          intro={category?.sensitive ? 'Romantic introductions are on. Only people who also turned it on can be suggested.' : 'One sentence is enough. Say who, and where or when if it matters.'}
          footer={
            <div className="space-y-3">
              <SaveProblem message={parse.error ? errorMessage(parse.error) : undefined} />
              <Button type="submit" size="lg" block busy={parse.isPending} busyLabel={`${name} is reading`} disabled={!state.text.trim()} next={`Shows what ${name} understood. Nothing starts yet.`}>Show me the plan</Button>
            </div>
          }
        >
          <TextArea label={`What should ${name} look for?`} rows={4} maxLength={1000} value={state.text} placeholder={category?.examples[0]} onChange={(event) => setDraft({ ...state, text: event.target.value })} />
          <h2 className="mt-7 mb-3 font-bold">Or start from one of these</h2>
          <ul className="grid gap-2.5">
            {(category ? category.examples : catalog.categories.filter(({ sensitive }) => !sensitive).slice(0, 4).map(({ examples }) => examples[0]!)).map((example) => (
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
  const needsCity = complete && !me.has_location && !draft.remote_ok
  return (
    <Frame
      part="review" title={complete ? 'Here is the plan' : 'One more thing'} stage={stage}
      intro={complete ? 'Check it. This is exactly what your agent will look for.' : undefined}
      onBack={() => { parse.reset(); start.reset(); setDraft({ ...state, part: 'describe', category: state.category ?? draft.category, text: state.text || draft.description || draft.objective || '' }) }}
      footer={complete && !datingOff && !needsCity ? (
        <div className="space-y-3">
          <SaveProblem message={start.error ? errorMessage(start.error) : undefined} />
          <Button size="lg" block busy={start.isPending} busyLabel={`Sending ${name} out`} disabled={parse.isPending} next={`${name} goes into the World and starts looking. Nobody is introduced to you without your yes.`} onClick={() => start.mutate()}>Send {name} out</Button>
        </div>
      ) : undefined}
    >
      <div className="space-y-7">
        {understood === false && <Banner tone="warning" title={complete ? 'That did not change the plan' : `${name} is not sure what you mean yet`}>{complete ? 'Say it another way, or tap one of the answers.' : 'Answer the question, or go back and say it another way.'}</Banner>}
        {parse.error && <SaveProblem message={errorMessage(parse.error)} />}
        {needsCity && <section className="space-y-3 rounded-lg bg-paper p-5 shadow-clay">
          <h2 className="font-bold">Where should I look?</h2>
          <p>For nearby introductions I use city centres. If you prefer, I can look for people open to meeting online.</p>
          <Button block onClick={() => go('place')}>Choose my city</Button>
          <Button block variant="secondary" onClick={() => setDraft({ ...state, draft: { ...draft, remote_ok: true, max_distance_km: undefined } })}>Look online instead</Button>
        </section>}
        {complete && <DraftSummary draft={draft} category={category?.label} where={needsCity ? 'Choose a city or online' : !me.has_location ? 'Online' : undefined} />}
        {datingOff && category && <DatingSwitch notice={category.notice ?? category.description} />}
        {question && <Ask key={question.text} question={question} busy={parse.isPending} optional={complete} onAnswer={(value) => parse.mutate(value)} />}
        {complete && <Refine key={draft.description} name={name} busy={parse.isPending} onChange={(value) => parse.mutate(value)} />}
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
          <ChoiceGroup multiple layout="wrap" legend={question.text} hint={optional ? 'This makes the search better. You can also leave it.' : undefined} value={picked} onChange={setPicked} options={choices} />
          <Button variant="secondary" className="mt-4" busy={busy} busyLabel="Updating the plan" disabled={!picked.length} onClick={() => onAnswer(sentence(picked))}>Add these times to the plan</Button>
        </>
      ) : (
        <>
          <h2 className="font-bold">{question.text}</h2>
          {optional && <p className="mt-1 text-[0.9375rem] text-sea-900">This makes the search better. You can also leave it.</p>}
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

function useDating() {
  const keep = useKeepMe()
  return useMutation({ mutationFn: () => call(api.PATCH('/v1/me', { body: { dating_opt_in: true } })), onSuccess: keep })
}

function DatingGate({ stage, notice, onBack }: { stage: React.ReactNode; notice: string; onBack: () => void }) {
  return (
    <Frame part="dating" title="Romantic introductions are off" stage={stage} onBack={onBack}>
      <DatingSwitch notice={notice} />
      <Button variant="secondary" className="mt-5" onClick={onBack}>Leave it off and choose something else</Button>
    </Frame>
  )
}

function DatingSwitch({ notice }: { notice: string }) {
  const dating = useDating()
  return (
    <section aria-label="Romantic introductions" className="space-y-5">
      <p>{notice}</p>
      <ConfirmAction
        trigger={(open) => <Button onClick={open}>Allow romantic introductions</Button>}
        title="Allow romantic introductions?"
        consequence="Your agent may then look for romantic matches when you ask it to, and may suggest you to others who also agreed. You can turn it off again in Settings, which ends any romantic search at once."
        confirmLabel="Allow romantic introductions"
        cancelLabel="Leave it off"
        onConfirm={() => dating.mutateAsync()}
      />
    </section>
  )
}
