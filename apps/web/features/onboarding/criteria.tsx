'use client'

import { useState, type ReactNode } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Banner, Button, TextArea } from '@/components'
import { useDraft } from '@/features/agent/draft'
import { errorMessage } from '@/lib/api/errors'
import { useFlow, useKeepMe, useReadyAgent } from './flow'
import { parseGoal, saveGoal } from './goal'
import { Ask, type Draft } from './intention'
import { SaveProblem } from '@/features/agent/look-panels'
import { needsReview, questionPrompt } from '@/features/intentions/approach'
import { MatchQuestionsEditor } from '@/features/intentions/approach-editor'
import type { Category } from '@/features/intentions/api'
import { useDropInvite, type Invite } from '@/features/links/api'
import { OwnerGoal } from '@/features/links/owner'
import { answers, startingGoal } from '@/features/links/starting-goal'
import { AgentStage, GuideStage } from './agent-stage'
import { Frame } from './frame'

const openings = [
  ['Friends', 'Find a friend to explore local cafés and go for a walk on Saturday mornings', 'friendship'],
  ['Sports', 'Find a relaxed tennis partner for weekend mornings', 'sports'],
  ['Learning', 'Find someone to practise Spanish with online after work', 'learning'],
  ['Co-founders', 'Meet a co-founder who wants to build an app for independent artists', 'entrepreneurship'],
  ['Mentors', 'Find a product design mentor who can give me feedback on my portfolio', 'mentorship'],
  ['Dating', 'Find someone interested in a serious relationship', 'dating'],
] as const

/** The one thing only the member can say. Everything after it is worked out and shown for approval. */
export function WhoToMeet() {
  const { me, goal, writeGoal, go, invite, ended } = useFlow()
  const keep = useKeepMe()
  const readyAgent = useReadyAgent()
  const drop = useDropInvite()
  return (
    <GoalSetup state={goal && goal.part !== 'skip' ? goal : invite ? startingGoal(invite, goal?.id) : { part: 'describe', text: '', id: goal?.id }} update={writeGoal} invite={invite}
      notice={ended && !goal && <Banner title={`${ended} isn’t looking for this right now`}>There’s nobody to talk to there, but you can still look for someone yourself.</Banner>}
      revisionKey={`${me.id}.goal-edit`} mode="onboarding" name={me.first_name}
      onOther={async () => {
        await drop.mutateAsync()
        writeGoal({ part: 'describe', text: '', id: goal?.id })
      }}
      onSaved={async next => {
        if (ended || (invite && !answers(invite, next.draft?.category))) await drop.mutateAsync()
        writeGoal(next)
        const goal = next.part !== 'skip'
        keep(await readyAgent(goal))
        go(goal ? 'match' : 'intention')
      }} />
  )
}

type SetupProps = {
  state: Draft
  update: (goal: Draft) => void
  revisionKey: string
  /** `questions` reopens a saved draft at what matters in a match. The others go straight on. */
  mode: 'onboarding' | 'new' | 'questions'
  name?: string
  free?: boolean
  category?: Category
  /** The shared goal this one answers. It starts out filled in. */
  invite?: Invite | null
  /** Leaves the shared goal for a blank one. */
  onOther?: () => Promise<void>
  notice?: ReactNode
  onBack?: () => void
  onSaved: (goal: Draft) => Promise<void> | void
}

/** The goal in the member's own words, then only the questions the agent cannot answer itself.
 * The caller owns the saved draft, navigation and any onboarding checkpoints. */
export function GoalSetup({ state, update, free, revisionKey, mode, name, category, invite, onOther, notice, onBack, onSaved }: SetupProps) {
  const [open, setOpen] = useState<number | null>(null)
  const [revision, revise] = useDraft<string>(revisionKey)
  const examples = category ? category.examples.map(idea => [idea, idea, category.id] as const) : openings
  const text = revision ?? state.text
  const value = state.draft
  const complete = !!(value?.category && value.objective)
  const straight = mode !== 'questions'
  // Their agent would have nothing to compare, so the member decides before anything is saved.
  const different = !!invite && complete && !answers(invite, value.category)
  const showing = state.part === 'review' && revision === null && !(straight && complete)
  const ready = showing && complete
  const parse = useMutation({
    mutationFn: async (answer?: string) => {
      const selected = category?.id ?? openings.find(([, idea]) => idea === text.trim())?.[2]
      let next = await parseGoal({ ...state, category: selected }, answer ?? text.trim(), answer !== undefined)
      // The link already says what kind of goal it is, unless their words do.
      if (invite && answer === undefined && !next.draft?.category) next = await parseGoal({ ...state, category: invite.category }, text.trim(), false)
      update(next)
      revise(null)
      if (!straight || !next.draft?.category || !next.draft.objective || (invite && !answers(invite, next.draft.category))) return
      const saved = await saveGoal(next)
      // Kept before moving on, so a retry changes this draft and never makes a second one.
      update(saved)
      await onSaved(saved)
    },
  })
  const save = useMutation({
    mutationFn: async (skip: boolean) => {
      const next: Draft = skip ? { part: 'skip', text: '', id: state.id } : await saveGoal({ ...state, part: 'review' })
      if (!skip) update(next)
      revise(null)
      await onSaved(next)
    },
  })
  const other = useMutation({ mutationFn: async () => {
    await onOther?.()
    revise(null)
  } })
  const busy = parse.isPending || save.isPending || other.isPending
  const incomplete = ready && needsReview(value)
  const editingQuestion = ready && open !== null
  const current = editingQuestion ? value.match_questions?.[open] : undefined
  const title = ready ? 'What matters in a match?' : showing ? 'One quick question' : invite ? 'What are you looking for?' : 'Who would you like to meet?'
  const prompt = ready ? questionPrompt(current)
    : showing ? 'I want to get this right before I set out.'
      : invite ? `${name ? `Nice to meet you, ${name}. ` : ''}Here’s a goal that fits ${invite.first_name}’s. Change anything you like.`
        : name ? `Nice to meet you, ${name}. Tell me who to look for and I’ll plan the rest.` : 'Tell me who to look for and I’ll plan the rest.'
  const change = (next: string) => {
    parse.reset()
    save.reset()
    revise(next)
  }
  // The same words were already understood, for example after a failed save or Back from the plan.
  const submit = () => different && text.trim() === state.text.trim() ? revise(null) : straight && complete && text.trim() === state.text.trim() ? save.mutate(false) : parse.mutate(undefined)

  if (different && revision === null) return (
    <Frame title={`This isn’t what ${invite.first_name} is looking for`} stageHeight="compact" inlineFooter part="different"
      stage={mode === 'onboarding' ? <GuideStage compact says="It’s your choice. Which one should I work on?" /> : <AgentStage compact says="It’s your choice. Which one should I work on?" />}
      onBack={() => change(state.text)}
      footer={<div className="space-y-5">
        <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
        <Button size="lg" block busy={busy} busyLabel="Saving" next={`I won’t contact ${invite.first_name}’s agent.`}
          onClick={() => save.mutate(false)}>Continue with my own goal</Button>
        <Button block variant="secondary" disabled={busy} next={`Goes back to a goal that fits ${invite.first_name}’s.`} onClick={() => update(startingGoal(invite, state.id))}>Go back to {invite.first_name}’s goal</Button>
      </div>}>
      <OwnerGoal page={invite} />
      <p className="mt-4 leading-snug [overflow-wrap:anywhere]">You wrote <strong>“{value.objective || state.text}”</strong>. That’s a different kind of goal, so your two agents would have nothing to talk about.</p>
    </Frame>
  )

  return (
    <Frame title={title} stageHeight="compact" inlineFooter
      onBack={editingQuestion ? () => setOpen(null) : showing && !ready ? () => change(state.text) : onBack && (() => {
        revise(null)
        onBack()
      })}
      part={ready ? 'questions' : showing ? 'clarify' : 'goal'}
      stage={mode === 'onboarding' ? <GuideStage compact says={prompt} /> : <AgentStage compact says={prompt} />}
      intro={ready && !editingQuestion && <><strong>Compatibility</strong> goes both ways. Your agent checks whether their answers fit what you want and yours fit what they want.</>}
      footer={!editingQuestion && <div className="space-y-2">
        <SaveProblem message={save.error ? errorMessage(save.error) : parse.error ? errorMessage(parse.error) : other.error ? errorMessage(other.error) : undefined} />
        {incomplete && <p className="text-sm font-bold text-clay-700">Finish or remove incomplete questions to continue.</p>}
        {ready ? (
          <Button size="lg" block busy={busy} busyLabel="Saving" disabled={incomplete} onClick={() => save.mutate(false)}>Save and see the plan</Button>
        ) : <>
          {!showing && <Button size="lg" block busy={busy} busyLabel="Working out a plan" disabled={!text.trim()} onClick={submit}>{mode === 'onboarding' || invite ? 'Next: compatibility' : 'Show me the plan'}</Button>}
          {mode === 'onboarding' && !state.id && !invite && <Button block variant="quiet" disabled={busy} onClick={() => save.mutate(true)}>Decide later</Button>}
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
          : <p>I didn’t catch that. Tap “Change goal” and say it another way.</p>}
      </div> : <fieldset className="min-w-0 space-y-4" disabled={busy}>
        <legend className="sr-only">Describe your goal</legend>
        {notice}
        {invite && <OwnerGoal page={invite} />}
        {category && <p className="font-bold text-moss-800">{category.label}</p>}
        <TextArea label={invite ? 'Your goal' : 'Tell me in your own words'} rows={2} maxLength={1000} value={text}
          hint={<>One sentence is enough. Nobody is contacted until you approve the plan.<span className="hidden [@media(pointer:coarse)]:inline"> You can say it with your keyboard’s microphone, too.</span></>}
          placeholder="I’d like a tennis partner for weekends." onChange={event => change(event.target.value)} />
        {invite ? <Button variant="quiet" className="-ml-3" busy={other.isPending} onClick={() => other.mutate()}>I’m looking for something else</Button> : <div>
          <p className="mb-2 font-bold text-bark">Or start from an example</p>
          <div className="flex flex-wrap gap-2">
            {examples.map(([label, idea]) => <button key={label} type="button" aria-pressed={text === idea}
              className="min-h-11 rounded-full bg-paper px-3.5 py-2 text-left text-[0.9375rem] font-bold ring-1 ring-ink/15 hover:bg-moss-100 aria-pressed:bg-moss-700 aria-pressed:text-paper"
              onClick={() => change(idea)}>{label}</button>)}
          </div>
        </div>}
        {free && <p className="text-sm text-bark">Free accounts can run one goal at a time.</p>}
      </fieldset>}
    </Frame>
  )
}
