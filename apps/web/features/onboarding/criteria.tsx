'use client'

import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Button, TextArea } from '@/components'
import { useDraft } from '@/features/agent/draft'
import { errorMessage } from '@/lib/api/errors'
import { finishStep, useFlow, useKeepMe } from './flow'
import { parseGoal, saveGoal } from './goal'
import { Ask, type Draft } from './intention'
import { SaveProblem } from '@/features/agent/look-panels'
import { needsReview } from '@/features/intentions/approach'
import { MatchQuestionsEditor } from '@/features/intentions/approach-editor'
import type { Category } from '@/features/intentions/api'
import { AgentStage, GuideStage } from './agent-stage'
import { Frame } from './frame'

const openings = [
  ['Friends', 'Find a friend to explore local cafés and go for a walk on Saturday mornings', 'friendship'],
  ['Dating', 'Find someone interested in a serious relationship', 'dating'],
  ['Learning', 'Find someone to practise Spanish with online after work', 'learning'],
  ['Co-founders', 'Meet a co-founder who wants to build an app for independent artists', 'entrepreneurship'],
  ['Mentors', 'Find a product design mentor who can give me feedback on my portfolio', 'mentorship'],
] as const

export function IntentCriteria({ fromReview = false }: { fromReview?: boolean }) {
  const { me, goal, writeGoal, go } = useFlow()
  const keep = useKeepMe()
  // A review edit survives a reload, but cannot change the plan until saved.
  const [editing, setEditing] = useDraft<Draft>(`${me.id}.review-edit`)
  const update = fromReview ? setEditing : writeGoal
  const state: Draft = (fromReview ? editing : null) ?? goal ?? { part: 'describe', text: '' }
  return (
    <GoalSetup state={state} update={update} free={me.plan === 'free'}
      revisionKey={`${me.id}.goal-edit${fromReview ? '.review' : ''}`}
      mode={fromReview ? 'revision' : 'onboarding'}
      onBack={fromReview ? () => { setEditing(null); go('intention') } : undefined}
      onSaved={async next => {
        writeGoal(next)
        setEditing(null)
        keep(await finishStep('criteria'))
        go(fromReview ? 'intention' : 'look')
      }} />
  )
}

type SetupProps = {
  state: Draft
  update: (goal: Draft) => void
  free: boolean
  revisionKey: string
  mode: 'onboarding' | 'revision' | 'new'
  category?: Category
  onBack?: () => void
  onSaved: (goal: Draft) => Promise<void> | void
}

/** Goal and private compatibility checks are identical for first and subsequent intents.
 * The caller owns the saved draft, navigation and any onboarding checkpoints. */
export function GoalSetup({ state, update, free, revisionKey, mode, category, onBack, onSaved }: SetupProps) {
  const [open, setOpen] = useState<number | null>(null)
  const [revision, revise] = useDraft<string>(revisionKey)
  const examples = category ? category.examples.map(idea => [idea, idea, category.id] as const) : openings
  const text = revision ?? state.text
  const value = state.draft
  const complete = !!(value?.category && value.objective)
  const showing = state.part === 'review' && revision === null
  const ready = showing && complete
  const parse = useMutation({
    mutationFn: (answer?: string) => {
      const selected = category?.id ?? openings.find(([, idea]) => idea === text.trim())?.[2]
      return parseGoal({ ...state, category: selected }, answer ?? text.trim(), answer !== undefined)
    },
    onSuccess: next => {
      update(next)
      revise(null)
    },
  })
  const save = useMutation({
    mutationFn: async (skip: boolean) => {
      const next: Draft = skip ? { part: 'skip', text: '', id: state.id } : await saveGoal(state)
      revise(null)
      await onSaved(next)
    },
  })
  const busy = parse.isPending || save.isPending
  const incomplete = ready && needsReview(value)
  const editingQuestion = ready && open !== null
  const current = editingQuestion ? value.match_questions?.[open] : undefined
  const title = ready ? 'What matters in a match?' : showing ? 'Let’s clarify your goal' : 'What’s your goal?'
  const prompt = ready
    ? current?.ask && !current.accept_any
      ? 'I may ask their agent this question if needed. Your answers stay private.'
      : 'Tell me your answer and what you’d accept. I’ll check both privately.'
    : showing ? 'A little more detail will help me pick the right questions.' : 'I can help you find a date, a co-founder or a new friend.'
  const intro = !showing
    ? <>An <strong>intent</strong> tells your agent who to look for. You can create several, each with its own matching criteria.</>
    : ready && !editingQuestion && <><strong>Compatibility</strong> goes both ways. Your agent checks whether their answers fit what you want and yours fit what they want.</>
  const change = (next: string) => {
    parse.reset()
    save.reset()
    revise(next)
  }

  return (
    <Frame title={title} stageHeight="compact" inlineFooter
      onBack={editingQuestion ? () => setOpen(null) : mode === 'new' && showing ? () => change(state.text) : onBack && (() => {
        revise(null)
        onBack()
      })}
      part={ready ? 'questions' : showing ? 'clarify' : 'goal'}
      stage={mode === 'new' ? <AgentStage compact says={prompt} /> : <GuideStage compact says={prompt} />}
      intro={intro}
      footer={!editingQuestion && <div className="space-y-2">
        <SaveProblem message={save.error ? errorMessage(save.error) : parse.error ? errorMessage(parse.error) : undefined} />
        {incomplete && <p className="text-sm font-bold text-clay-700">Finish or remove incomplete questions to continue.</p>}
        {ready ? <>
          <Button size="lg" block busy={busy} busyLabel="Saving" disabled={incomplete} onClick={() => save.mutate(false)}>
            {mode === 'onboarding' ? 'Meet my agent' : 'Save and review'}
          </Button>
        </> : <>
          {!showing && <Button size="lg" block busy={parse.isPending} busyLabel="Reading your goal" disabled={!text.trim() || busy} onClick={() => parse.mutate(undefined)}>
            Show matching questions
          </Button>}
          {complete && <Button block variant="secondary" disabled={busy} onClick={() => { parse.reset(); revise(null) }}>Keep my current goal</Button>}
          {!state.id && mode === 'onboarding' && <Button block variant="quiet" busy={save.isPending} busyLabel="Saving" disabled={busy} onClick={() => save.mutate(true)}>Decide later</Button>}
        </>}
      </div>}
    >
      {showing ? <div className="space-y-3">
        {!editingQuestion && <div className="flex items-center gap-3 border-b border-ink/15 pb-3">
          <p className="min-w-0 flex-1 leading-snug text-bark [overflow-wrap:anywhere]">{value?.objective || state.text}</p>
          <button type="button" className="min-h-11 shrink-0 text-sm font-bold text-moss-800 underline underline-offset-4" disabled={busy}
            onClick={() => change(state.text || value?.objective || '')}>Change goal</button>
        </div>}
        {ready ? <fieldset className="min-w-0" disabled={busy}>
          <legend className="sr-only">Private match questions</legend>
          <MatchQuestionsEditor value={value} guided={{ open, setOpen }} onChange={match_questions => {
            save.reset()
            update({ ...state, draft: { ...value, match_questions } })
          }} />
        </fieldset> : state.question
          ? <Ask key={state.question.text} question={state.question} busy={busy} optional={false} onAnswer={answer => parse.mutate(answer)} />
          : <p>Try a more specific goal so I can suggest relevant questions.</p>}
      </div> : <fieldset className="min-w-0 space-y-4" disabled={busy}>
        <legend className="sr-only">Describe your intent</legend>
        {category && <p className="font-bold text-moss-800">{category.label}</p>}
        <TextArea label="Tell me in your own words" rows={2} maxLength={1000} value={text}
          placeholder="I’d like a tennis partner for weekends." onChange={event => change(event.target.value)} />
        <div>
          <p className="mb-2 font-bold text-bark">Try an example</p>
          <div className="flex flex-wrap gap-2">
            {examples.map(([label, idea]) => <button key={label} type="button" aria-pressed={text === idea}
              className="min-h-11 rounded-full bg-paper px-3.5 py-2 text-[0.9375rem] font-bold ring-1 ring-ink/15 hover:bg-moss-100 aria-pressed:bg-moss-700 aria-pressed:text-paper"
              onClick={() => change(idea)}>{label}</button>)}
          </div>
        </div>
        {free && <p className="text-sm text-bark">Free accounts can run one intent at a time.</p>}
        {!!value?.match_questions?.length && <p className="text-sm text-bark">Switching to a different kind of connection starts a fresh set of questions.</p>}
      </fieldset>}
    </Frame>
  )
}
