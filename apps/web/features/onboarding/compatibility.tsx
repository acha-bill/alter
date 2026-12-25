'use client'

import { useMutation } from '@tanstack/react-query'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Button, ChoiceGroup, Icon, TextField } from '@/components'
import type { Catalog } from '@/features/agent/data'
import { SaveProblem } from '@/features/agent/look-panels'
import { AnswerField } from '@/features/intentions/answer-field'
import { answersFor, ANY_NOTE, ASKS, matchNote, newQuestion, questionError, suggestions, type MatchQuestion } from '@/features/intentions/approach'
import { answers } from '@/features/links/starting-goal'
import { api, call } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { AgentStage } from './agent-stage'
import { finishStep, useFlow, useKeepMe } from './flow'
import { Frame } from './frame'
import { asksAbout, parseGoal, saveGoal } from './goal'
import { Row, type Draft } from './intention'

const PRIVATE = 'Your answers stay private.'
const MOST = 8

type GoalQuestion = NonNullable<Draft['question']>
/** What is open over the list: a match question, one the goal left open, or the category. */
type Open = { part: 'match'; at?: number; text: string } | { part: 'goal'; at: number } | { part: 'category' }

/**
 * What makes a good match. It starts with what this step is for and the goal as it was understood.
 * The member picks the questions, writes their own, or goes on without any. The plan opens it again.
 */
export function Compatibility({ catalog }: { catalog: Catalog }) {
  const { goal, writeGoal, go, invite } = useFlow()
  const keep = useKeepMe()
  const state = goal!
  const draft = state.draft ?? {}
  const questions = draft.match_questions ?? []
  const category = catalog.categories.find(({ id }) => id === draft.category)
  const ideas = suggestions(draft.category)
  const [open, setOpen] = useState<Open | null>(null)

  // Reading the goal can leave a question about the other person. Dating's asks what its first idea here asks.
  // Each keeps the goal as it was, so a changed answer replaces the earlier one.
  const [asked, setAsked] = useState<{ question: GoalQuestion; before: Draft; answer: string }[]>([])
  const pending = draft.category !== 'dating' && asksAbout(state.question) === 'them' && !asked.some(({ question }) => question.text === state.question!.text) ? state.question! : null

  const save = useMutation({
    mutationFn: async (next: Draft) => writeGoal(await saveGoal(next)),
    onSuccess: () => setOpen(null),
  })
  const read = useMutation({
    mutationFn: async ({ from, text }: { from: Draft; text: string }) => writeGoal(await saveGoal({ ...await parseGoal(from, text, true), understood: true })),
    onSuccess: () => setOpen(null),
  })
  const finish = useMutation({
    mutationFn: async () => {
      if (!state.id) writeGoal(await saveGoal(state))
      return finishStep('privacy')
    },
    onSuccess: me => {
      keep(me)
      go('intention')
    },
  })
  const objective = draft.objective?.trim() ?? ''
  const suggest = useMutation({
    mutationFn: (body: { category: string; objective: string }) => call(api.POST('/v1/intentions/questions', { body })),
    gcTime: 0,
  })
  const current = suggest.variables?.objective === objective && suggest.variables.category === draft.category
  const taken = (text: string) => questions.some(({ question }) => question.trim().toLowerCase() === text.toLowerCase())
  const extra = (current ? suggest.data?.items ?? [] : []).filter(text => !taken(text) && !ideas.some(([known]) => known === text))

  const show = (next: Open) => {
    save.reset()
    read.reset()
    setOpen(next)
  }
  const shared = { onBack: () => setOpen(null), busy: save.isPending || read.isPending, error: save.error ?? read.error }
  const store = (match_questions: MatchQuestion[]) => save.mutate({ ...state, draft: { ...draft, match_questions } })

  if (open?.part === 'match') {
    const { at, text } = open
    const saved = at === undefined ? undefined : questions[at]
    return (
      <Both {...shared} text={text} saved={saved} suggested={ideas.some(([idea]) => idea === text)}
        others={questions.filter((_, index) => index !== at)}
        onSave={item => store(saved ? questions.map((old, index) => index === at ? item : old) : [...questions, item])}
        onRemove={saved && (() => store(questions.filter((_, index) => index !== at)))} />
    )
  }
  if (open?.part === 'goal') {
    const earlier = asked[open.at]
    const question = earlier?.question ?? pending
    if (question) return (
      <OneTap key={question.text} {...shared} question={question} answer={earlier?.answer ?? ''} onSave={answer => {
        const before = earlier?.before ?? state
        read.mutate({ from: { ...before, id: state.id, question: undefined, draft: { ...before.draft, match_questions: questions } }, text: answer }, {
          onSuccess: () => setAsked([...asked.slice(0, open.at), { question, before, answer }]),
        })
      }} />
    )
  }
  if (open?.part === 'category') return (
    <Frame title="What is this mainly for?" part="category" stageHeight="compact" onBack={shared.onBack}
      stage={<AgentStage compact says="Choose what fits best. I’ll suggest questions to match." />}
      intro={questions.length > 0 && 'A different category starts with new questions. The ones you answered are removed.'}
      footer={shared.error && <SaveProblem message={errorMessage(shared.error)} />}>
      <div className="flex flex-wrap gap-2.5" aria-busy={shared.busy}>
        {catalog.categories.map(({ id, label }) => (
          <button key={id} type="button" aria-pressed={id === draft.category} disabled={shared.busy}
            className="min-h-13 rounded-lg bg-paper px-4.5 py-3 text-left font-bold leading-snug shadow-clay ring-1 ring-ink/12 hover:bg-white disabled:opacity-60 aria-pressed:bg-moss-700 aria-pressed:text-paper"
            onClick={() => {
              if (id === draft.category) return setOpen(null)
              setAsked([])
              read.mutate({ from: { ...state, draft: { ...draft, category: undefined } }, text: `It's for ${label.charAt(0).toLowerCase()}${label.slice(1)}` })
            }}>{label}</button>
        ))}
      </div>
    </Frame>
  )

  const full = questions.length >= MOST
  const answered = questions.length + asked.length > 0
  return (
    <Frame title="What makes a good match?" part="list" stageHeight="compact"
      stage={<AgentStage compact says="I know who to look for. What should I check before I introduce you?" />}
      intro={<><strong className="text-ink">Compatibility goes both ways.</strong> Pick a question or write your own. Give your answer and the answers you’d like from them. I’ll ask {answers(invite, draft.category) ? `${invite!.first_name}’s agent` : 'their agent'} and compare the two.</>}
      footer={<div className="space-y-2">
        <SaveProblem message={finish.error ? errorMessage(finish.error) : undefined} />
        <Button size="lg" block variant={answered ? 'primary' : 'secondary'} busy={finish.isPending} busyLabel="Opening your plan" onClick={() => finish.mutate()}>{answered ? 'See my plan' : 'Skip and see my plan'}</Button>
      </div>}>
      <div className="space-y-5">
        <div className="flex items-center gap-3 border-y border-ink/12 py-2.5 leading-snug">
          <p className="min-w-0 flex-1 [overflow-wrap:anywhere]">
            <span className="block font-bold">{objective}</span>
            <span className="block text-[0.9375rem] text-bark">{category?.label}</span>
          </p>
          <button type="button" className="min-h-11 shrink-0 text-sm font-bold text-moss-800 underline underline-offset-4" onClick={() => show({ part: 'category' })}>Change category</button>
        </div>

        {answered && <List title="What I’ll check">
          {asked.map(({ question, answer }, at) => <Row key={question.text} icon="check" title={question.text}
            note={`Your answer: ${question.choices.find(({ value }) => value === answer)?.label ?? answer}`} onClick={() => show({ part: 'goal', at })} />)}
          {questions.map((item, at) => <Row key={item.question} icon="check" title={item.question} note={summary(item, questions)}
            onClick={() => show({ part: 'match', at, text: item.question })} />)}
        </List>}

        {full ? <p className="text-bark">That’s all eight questions. Remove one to add another.</p> : <div>
          <List title={<>{answered ? 'Add another question' : 'Choose what matters to you'} <span className="font-normal text-bark">(optional)</span></>}>
            <Row icon="edit" title="Write your own question" note="Ask anything that matters to you" onClick={() => show({ part: 'match', text: '' })} />
            {pending && <Row icon="plus" title={pending.text} note={pending.choices.map(({ label }) => label).join(' · ')} onClick={() => show({ part: 'goal', at: asked.length })} />}
            {ideas.filter(([text]) => !taken(text)).map(([text, ...options]) =>
              <Row key={text} icon="plus" title={text} note={options.join(' · ')} onClick={() => show({ part: 'match', text })} />)}
            {extra.map(text => <Row key={text} icon="plus" title={text} note={answersFor(text).join(' · ') || 'Answer in your own words'} onClick={() => show({ part: 'match', text })} />)}
          </List>
          {category && !(current && suggest.isSuccess) && <Button variant="quiet" className="mt-1 -ml-3" busy={suggest.isPending} busyLabel="Finding more ideas"
            onClick={() => suggest.mutate({ category: category.id, objective })}>Suggest more questions</Button>}
          {current && suggest.isError && <p role="status" className="mt-2 text-bark">I couldn’t find more ideas. Try again or write your own.</p>}
          {current && suggest.isSuccess && <p role="status" className="mt-2 text-[0.9375rem] text-bark">{extra.length ? 'I added more ideas to the list.' : 'I have no more ideas for this goal. You can write your own.'}</p>}
        </div>}
        <Private>{PRIVATE}</Private>
      </div>
    </Frame>
  )
}

function List({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <section>
      <h2 className="mb-2 font-bold">{title}</h2>
      <div className="divide-y divide-ink/10 overflow-hidden rounded-lg bg-paper shadow-clay ring-1 ring-ink/10">{children}</div>
    </section>
  )
}

function Private({ children }: { children: ReactNode }) {
  return (
    <p className="flex items-start gap-2 text-[0.9375rem] leading-snug text-moss-900">
      <Icon name="lock" size={18} className="mt-0.5 shrink-0" />
      {children}
    </p>
  )
}

/** Both sides on one line, the way the member gave them. */
function summary(item: MatchQuestion, all: MatchQuestion[]) {
  if (questionError(item, all)) return 'Not finished. Tap to finish or remove it'
  return `You: ${item.answer} · Them: ${item.accept_any ? 'any answer' : item.acceptable.join(' or ')}${item.required ? ' · Must match' : ''}`
}

type Shared = { busy: boolean; error: unknown; onBack: () => void }

/** One question on its own screen. Saving it goes back to the list. */
function Step({ title, says, busy, error, missing, onBack, onSave, onRemove, children }: Shared & {
  title: string
  says: string
  /** What is still needed before it can be saved. */
  missing?: string
  onSave: () => void
  onRemove?: () => void
  children: ReactNode
}) {
  return (
    <Frame title={title} part="question" stageHeight="compact" stage={<AgentStage compact says={says} />} onBack={onBack}
      footer={<div className="space-y-1">
        <SaveProblem message={error ? errorMessage(error) : undefined} />
        <p role="status" className="text-center text-[0.9375rem] font-bold text-moss-800">{missing}</p>
        <Button size="lg" block busy={busy} busyLabel="Saving" disabled={!!missing} onClick={onSave}>Save this question</Button>
        {onRemove ? <Button block variant="quiet" disabled={busy} onClick={onRemove}>Remove this question</Button>
          : <Button block variant="quiet" disabled={busy} onClick={onBack}>Back to all questions</Button>}
      </div>}>
      <fieldset className="min-w-0" disabled={busy}>
        <legend className="sr-only">{title}</legend>
        {children}
      </fieldset>
    </Frame>
  )
}

/** Something the goal left open. It has one side and becomes part of the plan. */
function OneTap({ question, answer, onSave, ...shared }: Shared & { question: GoalQuestion; answer: string; onSave: (answer: string) => void }) {
  const [picked, setPicked] = useState(answer)
  return (
    <Step {...shared} title={question.text} says="Just one answer here. It goes into your plan." missing={picked ? undefined : 'Tap an answer.'} onSave={() => onSave(picked)}>
      <ChoiceGroup hideLegend layout="wrap" legend={question.text} value={picked} onChange={setPicked} options={question.choices} />
    </Step>
  )
}

// Choices of our own beside the member's words. None of them can be typed.
const OTHER = '\u0000other'
const SAME = '\u0000same'
const ANY = '\u0000any'
const key = (text: string) => text.trim().toLowerCase()
const choice = (value: string) => ({ value, label: value })

/**
 * The member's answer, then what they would like the other person to say. The second half appears once the first is answered.
 * Without `suggested` it is the member's own question and they can word it. Setting a question up is what tells the agent to ask it.
 */
function Both({ text, suggested, saved, others, onSave, onRemove, ...shared }: Shared & {
  text: string
  suggested: boolean
  saved?: MatchQuestion
  others: MatchQuestion[]
  onSave: (item: MatchQuestion) => void
  onRemove?: () => void
}) {
  const [question, setQuestion] = useState(text)
  const options = answersFor(question)
  const offered = (value: string) => options.find(option => key(option) === key(value))
  const [answer, setAnswer] = useState(() => offered(saved?.answer ?? '') ?? saved?.answer ?? '')
  // What was saved in words goes back into the field it came from.
  const [start] = useState(() => {
    const own = saved && !offered(saved.answer) ? key(saved.answer) : null
    const wanted = saved?.acceptable ?? []
    const wish = wanted.filter(value => !offered(value) && key(value) !== own).join(' or ')
    return { wish, them: saved?.accept_any ? [ANY] : [...wanted.flatMap(value => offered(value) ?? (key(value) === own ? SAME : [])), ...(wish ? [OTHER] : [])] }
  })
  const [them, setThem] = useState<string[]>(start.them)
  const [wish, setWish] = useState(start.wish)
  const [must, setMust] = useState(!!saved?.required)
  const theirs = useRef<HTMLDivElement>(null)

  const words = answer.trim()
  const written = !!words && !offered(words)
  // They tap from the same answers, so a field for other words is only for open questions and for what was saved that way.
  const free = !options.length || !!start.wish
  // Other wording can bring other answers, so only what is on the screen counts.
  const chosen = them.filter(value => value === ANY || (value === OTHER ? free : value === SAME ? written : options.includes(value)))
  const any = chosen.includes(ANY)
  const accepted = chosen.flatMap(value => value === SAME ? words : value === OTHER ? wish.split(/\s+or\s+/i).map(part => part.trim()).filter(Boolean) : value)
  const item: MatchQuestion = {
    ...(saved ?? newQuestion()),
    question: question.trim(),
    answer: words,
    acceptable: any ? [] : accepted.filter((value, i) => accepted.findIndex(one => key(one) === key(value)) === i).slice(0, MOST),
    accept_any: any || undefined,
    required: must && !any,
    ask: true,
    answer_only: undefined,
  }
  const repeated = !!item.question && others.some(one => key(one.question) === key(item.question))
  const worded = /\S\s+\S/.test(item.question)
  // The same rules as everywhere else, checked with an answer that always passes on their side.
  const known = worded && !questionError({ ...item, acceptable: [], accept_any: true, required: false }, [item])
  const wanted = !any && !(chosen.includes(OTHER) && !wish.trim()) && accepted.length > 0
  // The button is never off without saying what it is waiting for.
  const missing = !worded ? 'Write your question first.'
    : repeated ? 'You already have this question. Change the words or go back.'
      : !known ? words ? 'I can’t compare that answer. Say what is true for you.' : 'Next: your answer.'
        : any ? undefined
          : !chosen.length ? 'Next: what you’d like them to say.'
            : !wanted ? 'Next: write the answer you’d like from them.' : undefined

  // On a phone the second half can open under the action, so bring it into view.
  const opened = useRef(known)
  useEffect(() => {
    if (known && !opened.current && !written) theirs.current?.scrollIntoView?.({ block: 'nearest', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' })
    opened.current = known
  }, [known, written])

  return (
    <Step {...shared} title={suggested ? text : saved ? 'Edit your question' : text ? 'Answer this question' : 'Write your own question'}
      says={suggested ? 'I’ll ask them this before I introduce you. Your answer first, then what you’d like to hear.' : 'What should I ask someone before I introduce you?'}
      missing={missing} onSave={() => onSave(item)} onRemove={onRemove}>
      <div className="space-y-5">
        {!suggested && <TextField label="Your question" hint="Ask “Do you…?” or “How tidy are you?” and you both get answers to tap." value={question} maxLength={160} autoComplete="off"
          onChange={event => setQuestion(event.target.value)} />}
        {worded && <AnswerField legend="Your answer" options={options} value={answer} onChange={setAnswer} />}
        {known && <div ref={theirs} className="animate-rise scroll-mb-44 space-y-5 [animation-duration:240ms]">
          <div className="space-y-3">
            <ChoiceGroup multiple layout="wrap" legend="What would you like them to say?" hint="Tap every answer you’d be happy with." value={chosen}
              options={[...options.map(choice), ...(written ? [{ value: SAME, label: 'The same as me' }] : []), ...(free ? [{ value: OTHER, label: 'A different answer' }] : []), { value: ANY, label: 'I don’t mind' }]}
              onChange={values => setThem(values.includes(ANY) && !any ? [ANY] : values.filter(value => value !== ANY))} />
            {chosen.includes(OTHER) && <TextField label="The answer you’d like from them" value={wish} maxLength={120} autoComplete="off" onChange={event => setWish(event.target.value)} />}
            {any && <p className="text-[0.9375rem] leading-snug text-bark">{ANY_NOTE}</p>}
            {!options.length && !any && <p className="text-[0.9375rem] leading-snug text-bark">They’ll answer this in their own words, and I only count the same words. A question with answers to tap finds more matches.</p>}
          </div>
          {wanted && <label className="flex min-h-11 cursor-pointer items-start gap-3 rounded-lg bg-paper px-4 py-3 leading-snug ring-1 ring-ink/12">
            <input type="checkbox" className="mt-0.5 size-5 shrink-0 accent-moss-700" checked={must} onChange={event => setMust(event.target.checked)} aria-labelledby="must-label" aria-describedby="must-note" />
            <span>
              <span id="must-label" className="block font-bold">Their answer must match</span>
              <span id="must-note" className="block text-[0.9375rem] text-bark">{matchNote(must)}</span>
            </span>
          </label>}
        </div>}
        <Private>{ASKS}</Private>
      </div>
    </Step>
  )
}
