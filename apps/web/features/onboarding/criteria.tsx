'use client'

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
import { GuideStage } from './agent-stage'
import { Frame } from './frame'

const guidance: Record<string, string> = {
  dating: 'Would you want a date who’s looking for the same kind of relationship?',
  entrepreneurship: 'You might want a co-founder whose strengths complement yours.',
  professional_networking: 'What could you and a new contact offer each other?',
  mentorship: 'What would make a mentoring session worth your time?',
  friendship: 'Would you rather meet a friend one on one or in a group?',
  sports: 'Would you enjoy playing with someone more competitive?',
  travel: 'A travel partner can love the same city and want a different pace.',
  entertainment: 'What would you both look forward to doing on a night out?',
  community: 'What kind of gathering would help you feel at home?',
  learning: 'How would you like to practise together?',
  parenthood: 'What would make it easy to meet another parent?',
  creative_collaboration: 'What kind of project would you want to take on together?',
  fitness: 'How often would you want to train with a partner?',
  volunteering: 'Is this a one-off event or a regular commitment?',
  shared_activities: 'What would make an outing work for both of you?',
}

const openings = [
  ['Make friends', 'Find a friend to explore local cafés and go for a walk on Saturday mornings', 'friendship'],
  ['Find a relationship', 'Find someone interested in a serious relationship', 'dating'],
  ['Learn together', 'Find someone to practise Spanish with online after work', 'learning'],
  ['Build something', 'Meet a co-founder who wants to build an app for independent artists', 'entrepreneurship'],
  ['Find a mentor', 'Find a product design mentor who can give me feedback on my portfolio', 'mentorship'],
] as const

export function IntentCriteria({ fromReview = false }: { fromReview?: boolean }) {
  const { me, goal, writeGoal, go } = useFlow()
  const keep = useKeepMe()
  // A review edit survives a reload, but cannot change the plan until saved.
  const [editing, setEditing] = useDraft<Draft>(`${me.id}.review-edit`)
  const [revision, revise] = useDraft<string>(`${me.id}.goal-edit${fromReview ? '.review' : ''}`)
  const update = fromReview ? setEditing : writeGoal
  const state: Draft = (fromReview ? editing : null) ?? goal ?? { part: 'describe', text: '' }
  const text = revision ?? state.text
  const value = state.draft
  const complete = !!(value?.category && value.objective)
  const showing = state.part === 'review' && revision === null
  const ready = showing && complete
  const parse = useMutation({
    mutationFn: (answer?: string) => {
      const category = openings.find(([, idea]) => idea === text.trim())?.[2]
      return parseGoal({ ...state, category }, answer ?? text.trim(), answer !== undefined)
    },
    onSuccess: next => {
      update(next)
      revise(null)
    },
  })
  const save = useMutation({
    mutationFn: async (skip: boolean) => {
      const next: Draft = skip ? { part: 'skip', text: '', id: state.id } : await saveGoal(state)
      writeGoal(next)
      setEditing(null)
      revise(null)
      return finishStep('criteria')
    },
    onSuccess: next => {
      keep(next)
      go(fromReview ? 'intention' : 'look')
    },
  })
  const busy = parse.isPending || save.isPending
  const incomplete = ready && needsReview(value)
  const prompt = ready
    ? guidance[value.category!] ?? 'Which details would make a first meeting worthwhile?'
    : 'You might want a date who shares your interests and a co-founder who brings different skills.'
  const change = (next: string) => {
    parse.reset()
    save.reset()
    revise(next)
  }

  return (
    <Frame title="Who would be a good match?" inlineFooter
      onBack={fromReview ? () => {
        setEditing(null)
        revise(null)
        go('intention')
      } : undefined}
      part={ready ? 'questions' : showing ? 'clarify' : 'goal'}
      stage={<GuideStage says={prompt} />}
      intro={ready
        ? 'Each intent has its own matching profile. You can set different criteria for each one.'
        : <>An <strong>intent</strong> is a goal for your agent. You can create several, each with its own matching profile and criteria.{me.plan === 'free' && ' On Free, one intent can be active at a time.'}</>}
      footer={<div className="space-y-2">
        <SaveProblem message={save.error ? errorMessage(save.error) : parse.error ? errorMessage(parse.error) : undefined} />
        {incomplete && <p className="text-sm font-bold text-clay-700">Finish or remove incomplete questions to continue.</p>}
        {ready ? <>
          {!value.match_questions?.length && <p className="text-sm text-bark">You can continue with just your goal and add questions later.</p>}
          <Button size="lg" block busy={busy} busyLabel="Saving" disabled={incomplete} onClick={() => save.mutate(false)}>
            {fromReview ? 'Save and review' : 'Meet my agent'}
          </Button>
        </> : <>
          {!showing && <Button size="lg" block busy={parse.isPending} busyLabel="Reading your goal" disabled={!text.trim() || busy} onClick={() => parse.mutate(undefined)}>
            Show matching questions
          </Button>}
          {complete && <Button block variant="secondary" disabled={busy} onClick={() => { parse.reset(); revise(null) }}>Keep my current goal</Button>}
          {!state.id && !fromReview && <Button block variant="quiet" busy={save.isPending} busyLabel="Saving" disabled={busy} onClick={() => save.mutate(true)}>Decide later</Button>}
        </>}
      </div>}
    >
      {showing ? <div className="space-y-5">
        <div className="rounded-lg bg-moss-100 px-4 py-3 text-moss-900">
          <div className="flex items-center justify-between gap-2">
            <h2 className="font-bold">Your intent</h2>
            <Button variant="quiet" className="-mr-3" disabled={busy} onClick={() => change(state.text || value?.objective || '')}>Change goal</Button>
          </div>
          <p className="leading-snug [overflow-wrap:anywhere]">{value?.objective || state.text}</p>
        </div>
        {ready ? <fieldset className="min-w-0" disabled={busy}>
          <legend className="sr-only">Private match questions</legend>
          <MatchQuestionsEditor value={value} guided onChange={match_questions => {
            save.reset()
            update({ ...state, draft: { ...value, match_questions } })
          }} />
        </fieldset> : state.question
          ? <Ask key={state.question.text} question={state.question} busy={busy} optional={false} onAnswer={answer => parse.mutate(answer)} />
          : <p>Try a more specific goal so I can suggest relevant questions.</p>}
      </div> : <fieldset className="min-w-0 space-y-4" disabled={busy}>
        <legend className="sr-only">Describe your intent</legend>
        <TextArea label="Tell me in your own words" rows={3} maxLength={1000} value={text}
          placeholder="I’d love to meet someone for a Saturday walk and coffee." onChange={event => change(event.target.value)} />
        <div>
          <p className="mb-2 font-bold text-bark">Or start with an example</p>
          <div className="flex flex-wrap gap-2.5">
            {openings.map(([label, idea]) => <button key={label} type="button" aria-pressed={text === idea}
              className="min-h-12 rounded-full bg-paper px-4 py-2 font-bold shadow-clay ring-1 ring-ink/15 hover:bg-moss-100 aria-pressed:bg-moss-700 aria-pressed:text-paper"
              onClick={() => change(idea)}>{label}</button>)}
          </div>
        </div>
        {!!value?.match_questions?.length && <p className="text-sm text-bark">Switching to a different kind of connection starts a fresh set of questions.</p>}
      </fieldset>}
    </Frame>
  )
}
