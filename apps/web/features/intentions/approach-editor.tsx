'use client'

import { useEffect, useId, useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { api, call } from '@/lib/api/client'
import { Button, ChoiceGroup, Icon, IconButton, Segmented, TextArea, TextField } from '@/components'
import type { IntentionInput } from './api'
import { approachFor, newQuestion, questionError, suggestions, type Approach, type MatchQuestion } from './approach'

export function ApproachEditor({ value, onChange, disabled }: {
  value: IntentionInput
  onChange: (value: Required<Approach>) => void
  disabled?: boolean
}) {
  const approach = approachFor(value)
  return (
    <fieldset disabled={disabled} className="min-w-0 space-y-5 border-t border-ink/15 pt-5 [overflow-wrap:anywhere]">
      <legend className="sr-only">Matching criteria</legend>
      <MatchQuestionsEditor value={value} onChange={next => onChange({ ...approach, match_questions: next })} />
      <div>
        <p className="mb-2 font-bold">Priority for this search</p>
        <Segmented label="Priority for this search" value={String(approach.priority)} onChange={next => onChange({ ...approach, priority: Number(next) })}
          options={[{ value: '1', label: 'Low' }, { value: '2', label: 'Normal' }, { value: '3', label: 'High' }]} />
        <p className="mt-2 text-sm text-bark">When more than one intention fits, I’ll favour the one with higher priority.</p>
      </div>
    </fieldset>
  )
}

export function MatchQuestionsEditor({ value, onChange: update, guided }: {
  value: IntentionInput
  onChange: (questions: MatchQuestion[]) => void
  /** In onboarding only one question is in view while it is being edited. */
  guided?: { open: number | null; setOpen: (index: number | null) => void }
}) {
  const { match_questions: questions } = approachFor(value)
  const [expanded, setExpanded] = useState<number | null>(null)
  const { open, setOpen } = guided ?? { open: expanded, setOpen: setExpanded }
  const suggestionsId = useId()
  const questionButton = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (open === null) return
    questionButton.current?.focus({ preventScroll: true })
    questionButton.current?.scrollIntoView?.({ block: 'start' })
  }, [open])
  const ideas = suggestions(value.category)
  const objective = value.objective?.trim()
  const suggest = useMutation({
    mutationFn: (body: { category: string; objective: string }) => call(api.POST('/v1/intentions/questions', { body })),
    gcTime: 0,
  })
  const current = suggest.variables?.objective === objective && suggest.variables?.category === value.category
  const prompts = ideas.map(([text]) => text)
  const extra = current ? suggest.data?.items ?? [] : []
  const available = [...new Set([...prompts, ...extra])].filter(text => !questions.some(q => q.question.trim().toLowerCase() === text.toLowerCase()))
  function add(question?: string) {
    setOpen(questions.length)
    // Auto-follow-up applies only to a newly picked, built-in prompt. Never
    // infer permission from an existing draft, free text or generated wording.
    const next = newQuestion(question)
    next.ask = !!guided && prompts.includes(next.question)
    update([...questions, next])
  }
  return (
    <section className="min-w-0 space-y-3 [overflow-wrap:anywhere]">
      {!guided && <div>
        <h2 className="display text-[1.55rem]">What matters to you?</h2>
        <p className="mt-1 leading-snug text-bark">Choose a question to tell me about yourself and what you’d like in someone else. I’ll use every answer to check whether you’re a good fit for each other.</p>
        <p className="mt-3 flex items-start gap-2 text-[0.9375rem] leading-snug text-moss-900">
          <Icon name="lock" size={18} className="mt-0.5 shrink-0" />
          Your answers and preferences stay private.
        </p>
      </div>}
      {questions.map((question, i) => {
        if (guided && open !== null && i !== open) return null
        const remove = <IconButton icon="close" label={`Remove question ${i + 1}`} onClick={() => {
          update(questions.filter((_, index) => i !== index))
          setOpen(null)
        }} />
        if (question.answer_only) return (
          <div key={i} className="rounded-lg bg-paper p-4 ring-1 ring-ink/10">
            <div className="flex items-center justify-between gap-2">
              <p className="font-bold">{question.question}</p>
              {remove}
            </div>
            <AnswerSummary item={question} onboarding={!!guided} />
            <Button variant="secondary" className="mt-3" onClick={() => {
              update(questions.map((q, index) => index === i ? { ...q, answer_only: undefined } : q))
              setOpen(i)
            }}>Set match preferences</Button>
          </div>
        )
        const error = questionError(question, questions)
        const editing = open === i
        const suggested = ideas.find(([text]) => text === question.question)?.slice(1) ?? []
        return (
          <div key={i} className="min-w-0 rounded-lg bg-paper p-4 shadow-clay ring-1 ring-ink/10 sm:p-5">
            <div className="flex items-center gap-2">
              <button ref={editing ? questionButton : undefined} type="button" aria-expanded={editing} className="flex min-h-11 scroll-mt-4 min-w-0 flex-1 items-center gap-2 text-left font-bold leading-snug" onClick={() => setOpen(editing ? null : i)}>
                <Icon name="forward" size={16} className={editing ? 'shrink-0 rotate-90' : 'shrink-0'} />
                {question.question || 'New question'}
              </button>
              {remove}
            </div>
            {editing ? <QuestionEditor onboarding={!!guided} item={question} options={suggested} onChange={next => update(questions.map((q, index) => index === i ? next : q))} /> : <AnswerSummary item={question} onboarding={!!guided} />}
            {error && <p className="mt-3 text-[0.9375rem] leading-snug text-bark" role="status">{error}</p>}
            {editing && <Button variant={guided ? "primary" : "secondary"} block icon="check" disabled={!!error} className="mt-4" onClick={() => setOpen(null)}>Done with this question</Button>}
          </div>
        )
      })}
      {open === null && questions.length === 8 && <p className="text-sm text-bark">All eight questions are in use. Remove one to add another.</p>}
      {(open === null || !questions[open]) && questions.length < 8 && <>
        {available.length > 0 && <div className="space-y-2">
          <p className="text-sm font-bold text-bark">{questions.length ? 'Add another question' : guided ? 'Choose a question · Optional' : 'Suggested for this search'}</p>
          {available.map((text, index) => {
            if (guided) return (
              <button type="button" key={text} onClick={() => add(text)}
                className="flex min-h-14 w-full items-center justify-between gap-3 rounded-lg bg-paper px-4 py-3 text-left font-bold leading-snug ring-1 ring-ink/10 hover:bg-moss-100">
                {text}<Icon name="plus" size={20} className="shrink-0 text-moss-800" />
              </button>
            )
            const options = ideas.find(([question]) => question === text)?.slice(1)
            const descriptionId = `${suggestionsId}-${index}`
            return <div key={text} className="relative flex min-h-13 w-full items-center gap-3 rounded-lg bg-paper p-4 leading-snug shadow-clay ring-1 ring-ink/10 hover:bg-moss-100">
              <div className="min-w-0 flex-1">
                <button type="button" className="min-h-11 text-left font-bold after:absolute after:inset-0 after:rounded-lg"
                  aria-describedby={options ? descriptionId : undefined} onClick={() => add(text)}>{text}</button>
                {options && <p id={descriptionId} className="mt-1 text-sm text-bark">{options.join(' · ')}</p>}
              </div>
              <span className="grid size-8 shrink-0 place-items-center rounded-full bg-moss-100 text-moss-800"><Icon name="plus" size={18} /></span>
            </div>
          })}
        </div>}
        <div className="flex flex-wrap gap-2">
          <Button variant={guided ? "quiet" : "secondary"} icon="plus" onClick={() => add()}>Write a question</Button>
          {value.category && objective && <Button variant="quiet" busy={suggest.isPending} busyLabel="Finding ideas"
            onClick={() => suggest.mutate({ category: value.category!, objective })}>{guided ? 'More ideas' : 'Suggest questions for my goal'}</Button>}
        </div>
        {current && suggest.isError && <p role="status" className="text-bark">I couldn’t suggest more questions. Try again or write your own.</p>}
        {current && suggest.isSuccess && <p role="status" className="text-bark">{available.some(text => !prompts.includes(text)) ? 'New ideas are above. Choose one to add it.' : 'I have no more suggestions for this goal.'}</p>}
      </>}
    </section>
  )
}

function QuestionEditor({ item, options, onChange, onboarding }: { onboarding: boolean; item: MatchQuestion; options: string[]; onChange: (item: MatchQuestion) => void }) {
  const [editPrompt, setEditPrompt] = useState(!item.question)
  const [writeAnswer, setWriteAnswer] = useState(!!item.answer && !options.includes(item.answer))
  const answers = item.acceptable
  const choices = options.map(value => ({ value, label: value }))
  const [typing, setTyping] = useState<number | null>(null)
  const selected = answers.filter((a, i) => i !== typing && options.includes(a))
  const custom = answers.filter((a, i) => i === typing || !options.includes(a))
  if (!options.length && !custom.length) custom.push('')
  function chooseAnswers(acceptable: string[]) {
    onChange({ ...item, acceptable, accept_any: undefined })
  }
  const updateCustom = (items: string[]) => chooseAnswers([...selected, ...items])
  return (
    <div className={onboarding ? "space-y-3" : "space-y-4"}>
      {!editPrompt
        ? <Button variant="quiet" className="-ml-3" onClick={() => setEditPrompt(true)}>Edit question</Button>
        : <TextArea label="Your question" rows={2} maxLength={160} value={item.question}
          onChange={e => onChange({ ...item, question: e.target.value, ask: false })} />}
      <div className="space-y-2 border-t border-ink/10 pt-3">
        {options.length > 0 && <fieldset className="min-w-0">
          <legend className="mb-2 font-bold">Your answer</legend>
          <div className="flex flex-wrap gap-2">
            {options.map(answer => (
              <button key={answer} type="button" aria-pressed={item.answer === answer}
                className="min-h-11 rounded-full bg-oat px-3.5 py-2 font-bold aria-pressed:bg-moss-700 aria-pressed:text-paper"
                onClick={() => { setWriteAnswer(false); onChange({ ...item, answer: item.answer === answer ? '' : answer }) }}>{answer}</button>
            ))}
            {!writeAnswer && <Button variant="quiet" onClick={() => setWriteAnswer(true)}>Write my answer</Button>}
          </div>
        </fieldset>}
        {(!options.length || writeAnswer) && <TextField label={options.length ? 'In your own words' : 'Your answer'} value={item.answer} maxLength={120}
          onChange={e => onChange({ ...item, answer: e.target.value })} />}
      </div>
      <div className={onboarding ? "space-y-2 border-t border-ink/10 pt-3" : "space-y-2 rounded-lg bg-moss-50 p-3 sm:p-4"}>
        {!!options.length && <ChoiceGroup multiple layout="wrap" legend={onboarding ? "Answers you’d accept" : "What works for you in a match?"}
          className={onboarding ? '[&_[data-choice]]:min-h-11 [&_[data-choice]]:px-3 [&_[data-choice]]:py-2 [&_[data-choice]]:shadow-none' : undefined}
          hint="Choose all that work for you." value={selected}
          onChange={values => chooseAnswers([...values, ...custom])}
          options={choices.map(option => ({ ...option, disabled: answers.length >= 8 && !selected.includes(option.value) }))} />}
        {custom.map((answer, i) => <div key={i} className="flex items-end gap-2">
          <TextField className="min-w-0 flex-1" required={!item.accept_any && !selected.length && custom.length === 1} label={options.length ? 'Another answer you’d accept' : i === 0 ? 'Answers you’d accept' : `Accepted answer ${i + 1}`} maxLength={120} value={answer}
            onChange={e => { setTyping(selected.length + i); updateCustom(custom.map((a, j) => i === j ? e.target.value : a)) }}
            onBlur={() => setTyping(null)} />
          {(answer || custom.length > 1 || options.length > 0) && <IconButton icon="close" label={`Remove accepted answer ${i + 1}`} onClick={() => updateCustom(custom.filter((_, j) => j !== i))} />}
        </div>)}
        <div className="flex flex-wrap items-center gap-x-4">
          <label className="flex min-h-11 cursor-pointer items-center gap-2 font-bold">
            <input type="checkbox" className="size-5 shrink-0 accent-moss-700" checked={!!item.accept_any}
              onChange={event => {
                setTyping(null)
                onChange({ ...item, accept_any: event.target.checked || undefined, acceptable: [], required: false })
              }} />
            Any answer is fine
          </label>
          {!item.accept_any && answers.length < 8 && !custom.some(a => !a.trim()) && <Button variant="quiet" icon="plus" onClick={() => updateCustom([...custom, ''])}>Add another answer</Button>}
        </div>
      </div>
      {item.accept_any ? (
        <p className="text-[0.9375rem] leading-snug text-bark">Your answer still helps check their preferences. Their answer won’t affect who your agent suggests.</p>
      ) : <div className="space-y-4">
        <div className="border-t border-ink/10 pt-3">
          <p className="mb-2 font-bold">How much does this matter?</p>
          <Segmented label="How much does this matter?" value={item.required ? 'must' : 'prefer'}
            onChange={choice => onChange({ ...item, required: choice === 'must' })}
            options={[{ value: 'prefer', label: 'Preferred' }, { value: 'must', label: 'Required' }]} />
          <p className="mt-2 text-[0.9375rem] leading-snug text-bark">
            {item.required ? 'I’ll only suggest an introduction if their answer fits.' : 'I’ll favour people whose answers fit. I can still suggest others.'}
          </p>
        </div>
        {!onboarding && <div>
          <p className="mb-2 font-bold">If their answer is missing</p>
          <Segmented label="If their answer is missing" value={item.ask ? 'allow' : 'private'}
            onChange={choice => onChange({ ...item, ask: choice === 'allow' })}
            options={[{ value: 'private', label: 'Keep private' }, { value: 'allow', label: 'Allow follow-up' }]} />
          <p className="mt-2 text-[0.9375rem] leading-snug text-bark" role="status">
            {item.ask
              ? 'I can raise the question with their agent. They may see the question, but your answers and preferences stay private.'
              : item.required
                ? 'I won’t bring up the question. Without an answer that fits, I’ll skip the introduction.'
                : 'I’ll check existing answers privately. I won’t bring up the question with their agent.'}
          </p>
        </div>}
      </div>}
    </div>
  )
}

function AnswerSummary({ item, onboarding }: { item: MatchQuestion; onboarding: boolean }) {
  const accepted = item.acceptable.filter(a => a.trim()).join(' or ')
  return (
    <div className="space-y-1 text-[0.9375rem] text-bark">
      <p>Your answer · {item.answer.trim() || 'Not answered'}</p>
      {item.answer_only ? <p>Private answer from Agent updates</p>
        : item.accept_any ? <p>Any answer is fine</p>
        : accepted ? <p>{item.required ? 'Required' : 'Preferred'} · {accepted}</p>
        : <p>No preference selected yet</p>}
      {!onboarding && !item.answer_only && !item.accept_any && <p>{item.ask ? 'Follow-up allowed' : 'No follow-up'}</p>}
    </div>
  )
}

export function ApproachSummary({ value, onboarding = false }: { value: IntentionInput; onboarding?: boolean }) {
  const { match_questions, priority } = approachFor(value)
  return (
    <div className="space-y-3 rounded-lg bg-moss-100 p-4 [overflow-wrap:anywhere]">
      <p className="font-bold">{['Low', 'Normal', 'High'][priority - 1]} priority</p>
      {match_questions.map(item => <div key={item.question} className="border-t border-ink/15 pt-3">
        <p className="font-bold">{item.question}</p>
        <AnswerSummary item={item} onboarding={onboarding} />
      </div>)}
    </div>
  )
}
