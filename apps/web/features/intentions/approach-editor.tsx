'use client'

import { useEffect, useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { api, call } from '@/lib/api/client'
import { Button, ChoiceGroup, Icon, IconButton, Segmented, TextArea, TextField } from '@/components'
import { useCatalog, type IntentionInput } from './api'
import { approachFor, newQuestion, questionError, suggestions, type Approach, type MatchQuestion } from './approach'

export const voiceExamples: Record<string, string> = {
  warm_encourager: 'I’ll look for something you both enjoy and ask what would make meeting up feel easy.',
  quiet_observer: 'I’ll listen for a shared interest and ask one thoughtful follow-up.',
  playful_sidekick: 'I’ll break the ice with something light, then see what you both get excited about.',
  straight_shooter: 'I’ll get to the point and check the important details early.',
  curious_explorer: 'I’ll follow a shared interest and ask what drew each of you to it.',
  practical_planner: 'I’ll ask about timing and what a first meeting could look like.',
  gracious_host: 'I’ll ask what would make both of you feel welcome.',
  careful_researcher: 'I’ll check what’s still uncertain before suggesting a meeting.',
  bold_starter: 'I’ll take the first step and ask about a concrete way to get together.',
  dry_wit: 'I’ll keep it brief, with a little dry humour when it fits.',
  calm_agent: 'I’ll give the conversation room to develop and check what feels comfortable.',
  storyteller: 'I’ll invite a story about a shared interest and see where it leads.',
}

export function useVoice(value: IntentionInput) {
  const { data } = useCatalog()
  return data?.personalities.find(item => item.id === approachFor(value).personality_id)
}

export function ApproachEditor({ value, onChange, disabled }: {
  value: IntentionInput
  onChange: (value: Required<Approach>) => void
  disabled?: boolean
}) {
  const { data, isError, refetch } = useCatalog()
  const approach = approachFor(value)
  const { personality_id: voice, priority } = approach
  const [more, setMore] = useState(false)
  const personalities = data?.personalities ?? []
  const selected = personalities.find(item => item.id === voice)
  const recommended = [approachFor({ category: value.category }).personality_id, 'curious_explorer', 'straight_shooter', 'warm_encourager']
  const short = [...new Set([voice, ...recommended])].slice(0, 3)
  const choices = personalities.filter(item => more || short.includes(item.id))
  return (
    <fieldset disabled={disabled} className="min-w-0 space-y-5 border-t border-ink/15 pt-5 [overflow-wrap:anywhere]">
      <legend className="sr-only">How to pursue this intention</legend>
      <section>
        <h2 className="display text-[1.55rem]">Personality for this intention</h2>
        <p className="mt-1 text-[0.9375rem] text-bark">Choose how I approach other agents for this search. My voice with you stays the same.</p>
        {isError && !data && <Button className="mt-2" variant="secondary" onClick={() => void refetch()}>Reload personalities</Button>}
        {choices.length > 0 && <div className="mt-3">
          <ChoiceGroup layout="wrap" legend="Conversation style" hideLegend value={voice} onChange={personality_id => onChange({ ...approach, personality_id })}
            options={choices.map(item => ({ value: item.id, label: item.name }))} />
          {personalities.length > short.length && <Button className="-ml-3 mt-1" variant="quiet" aria-expanded={more} onClick={() => setMore(!more)}>{more ? 'Show fewer personalities' : 'See all personalities'}</Button>}
        </div>}
        {selected && <p role="status" className="mt-2 rounded-lg bg-moss-100 px-4 py-3 leading-snug text-moss-900"><strong>{selected.name}</strong> · {voiceExamples[voice] ?? selected.promise}</p>}
      </section>
      <MatchQuestionsEditor value={value} onChange={next => onChange({ ...approach, match_questions: next })} />
      <div>
        <p className="mb-2 font-bold">Priority for this search</p>
        <Segmented label="Priority for this search" value={String(priority)} onChange={next => onChange({ ...approach, priority: Number(next) })}
          options={[{ value: '1', label: 'Low' }, { value: '2', label: 'Normal' }, { value: '3', label: 'High' }]} />
        <p className="mt-2 text-sm text-bark">When more than one intention fits, I’ll favour the one with higher priority.</p>
      </div>
    </fieldset>
  )
}

export function MatchQuestionsEditor({ value, onChange: update, guided = false }: {
  value: IntentionInput
  onChange: (questions: MatchQuestion[]) => void
  guided?: boolean
}) {
  const { match_questions: questions } = approachFor(value)
  const [open, setOpen] = useState<number | null>(null)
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
    update([...questions, newQuestion(question)])
  }
  return (
    <section className="min-w-0 space-y-3 [overflow-wrap:anywhere]">
      {!guided && <div>
        <h2 className="display text-[1.55rem]">Match questions</h2>
        <p className="mt-1 text-[0.9375rem] text-bark">Pick a suggestion or write your own. We compare answers privately in both directions. Only questions you allow can come up in conversation.</p>
      </div>}
      {questions.map((question, i) => {
        const error = questionError(question, questions)
        const editing = open === i
        const suggested = ideas.find(([text]) => text === question.question)?.slice(1) ?? []
        return (
          <div key={i} className="min-w-0 rounded-lg bg-paper p-4 shadow-clay ring-1 ring-ink/10">
            <div className="flex items-center gap-2">
              <button ref={editing ? questionButton : undefined} type="button" aria-expanded={editing} className="flex min-h-11 scroll-mt-24 min-w-0 flex-1 items-center gap-2 text-left font-bold leading-snug" onClick={() => setOpen(editing ? null : i)}>
                <Icon name="forward" size={16} className={editing ? 'shrink-0 rotate-90' : 'shrink-0'} />
                {question.question || 'New question'}
              </button>
              <IconButton icon="close" label={`Remove question ${i + 1}`} onClick={() => { update(questions.filter((_, index) => i !== index)); setOpen(null) }} />
            </div>
            {editing ? <QuestionEditor guided={guided} item={question} options={suggested} onChange={next => update(questions.map((q, index) => index === i ? next : q))} /> : <AnswerSummary item={question} />}
            {error && <p className="mt-3 text-sm font-bold text-clay-700" role="status">{error}</p>}
            {editing && <Button variant="quiet" disabled={!!error} className="mt-2" onClick={() => setOpen(null)}>Done with this question</Button>}
          </div>
        )
      })}
      {questions.length === 8 && <p className="text-sm text-bark">All eight questions are in use. Remove one to add another.</p>}
      {questions.length < 8 && <>
        {available.length > 0 && <div className="space-y-2">
          <p className="text-sm font-bold text-bark">{guided ? (questions.length ? 'Add another question' : 'Choose a question to start') : 'Suggested for this search'}</p>
          {available.map(text => <button type="button" key={text} className="flex min-h-12 w-full items-center gap-3 rounded-lg bg-paper px-4 py-3 text-left font-bold leading-snug shadow-clay ring-1 ring-ink/10 hover:bg-moss-100" onClick={() => add(text)}>
            <Icon name="plus" size={18} className="shrink-0 text-moss-700" />{text}
          </button>)}
        </div>}
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" icon="plus" onClick={() => add()}>Write a question</Button>
          {value.category && objective && <Button variant="quiet" busy={suggest.isPending} busyLabel="Finding ideas"
            onClick={() => suggest.mutate({ category: value.category!, objective })}>Suggest questions for my goal</Button>}
        </div>
        {current && suggest.isError && <p role="status" className="text-bark">I couldn’t suggest more questions. Try again or write your own.</p>}
        {current && suggest.isSuccess && <p role="status" className="text-bark">{available.some(text => !prompts.includes(text)) ? 'New ideas are above. Choose one to add it.' : 'I have no more suggestions for this goal.'}</p>}
      </>}
    </section>
  )
}

function QuestionEditor({ guided, item, options, onChange }: { guided: boolean; item: MatchQuestion; options: string[]; onChange: (item: MatchQuestion) => void }) {
  const [editPrompt, setEditPrompt] = useState(false)
  const answers = item.acceptable
  const choices = options.map(value => ({ value, label: value }))
  const [typing, setTyping] = useState<number | null>(null)
  const selected = answers.filter((a, i) => i !== typing && options.includes(a))
  const custom = answers.filter((a, i) => i === typing || !options.includes(a))
  if (!options.length && !custom.length) custom.push('')
  const updateCustom = (items: string[]) => onChange({ ...item, acceptable: [...selected, ...items] })
  return (
    <div className="mt-3 space-y-4">
      {guided && options.length > 0 && !editPrompt
        ? <Button variant="quiet" className="-ml-3" onClick={() => setEditPrompt(true)}>Edit question</Button>
        : <TextArea label="Your question" rows={2} maxLength={160} value={item.question}
          onChange={e => { setEditPrompt(true); onChange({ ...item, question: e.target.value, ask: false }) }} />}
      <div>
        <TextField label="Your answer" optional hint="Private. Leave blank if you’re unsure." value={item.answer} maxLength={120}
          onChange={e => onChange({ ...item, answer: e.target.value })} />
        {options.length > 0 && <div className="mt-2 flex flex-wrap gap-2">{options.map(answer => (
          <button key={answer} type="button" aria-pressed={item.answer === answer} className="min-h-11 rounded-full bg-oat px-3 text-sm font-bold aria-pressed:bg-moss-700 aria-pressed:text-paper" onClick={() => onChange({ ...item, answer: item.answer === answer ? '' : answer })}>{answer}</button>
        ))}</div>}
      </div>
      <div className="space-y-2">
        {!!options.length && <ChoiceGroup multiple layout="wrap" legend="Answers you’d accept" hint="Choose any that work for you." value={selected}
          onChange={values => onChange({ ...item, acceptable: [...values, ...custom] })}
          options={choices.map(option => ({ ...option, disabled: answers.length >= 8 && !selected.includes(option.value) }))} />}
        {custom.map((answer, i) => <div key={i} className="flex items-end gap-2">
          <TextField className="min-w-0 flex-1" optional label={options.length ? 'Another answer you’d accept' : i === 0 ? 'Answers you’d accept' : `Accepted answer ${i + 1}`} maxLength={120} value={answer}
            onChange={e => { setTyping(selected.length + i); updateCustom(custom.map((a, j) => i === j ? e.target.value : a)) }}
            onBlur={() => setTyping(null)} />
          {(answer || custom.length > 1 || options.length > 0) && <IconButton icon="close" label={`Remove accepted answer ${i + 1}`} onClick={() => updateCustom(custom.filter((_, j) => j !== i))} />}
        </div>)}
        {answers.length < 8 && !custom.some(a => !a.trim()) && <Button variant="quiet" icon="plus" onClick={() => updateCustom([...custom, ''])}>Add another answer</Button>}
      </div>
      <ChoiceGroup layout="wrap" legend="How much does this matter?" value={item.required ? 'must' : 'prefer'} onChange={choice => onChange({ ...item, required: choice === 'must' })}
        options={[{ value: 'must', label: 'Required' }, { value: 'prefer', label: 'Preferred' }]} />
      <p className="text-sm text-bark">{item.required ? 'I need a compatible answer before suggesting an introduction. An unknown answer won’t count.' : 'A different answer can still lead to an introduction.'}</p>
      <label className="flex min-h-12 items-center gap-3 font-bold">
        <input type="checkbox" className="size-5 shrink-0 accent-moss-800" checked={item.ask} onChange={e => onChange({ ...item, ask: e.target.checked })} />
        Let my agent ask this question
      </label>
      <p className="text-sm text-bark">{item.ask ? 'The other agent and its owner may see the question. Leave out contact details and private information. Unsafe questions can’t be saved.' : 'The question stays private.'} Your answer and accepted answers stay private either way.</p>
    </div>
  )
}

function AnswerSummary({ item }: { item: MatchQuestion }) {
  return (
    <div className="space-y-1 text-[0.9375rem] text-bark">
      <p>Your answer · {item.answer.trim() || 'Unknown'}</p>
      <p>{item.required ? 'Required' : 'Preferred'} · {item.acceptable.filter(a => a.trim()).join(' or ') || 'Any answer'}</p>
      <p>{item.ask ? 'May ask the question' : 'Private comparison only'}</p>
    </div>
  )
}

export function ApproachSummary({ value }: { value: IntentionInput }) {
  const voice = useVoice(value)
  const { match_questions, priority } = approachFor(value)
  return (
    <div className="space-y-3 rounded-lg bg-moss-100 p-4 [overflow-wrap:anywhere]">
      <p className="font-bold">{voice?.name ?? 'Personality for this intention'} · {['Low', 'Normal', 'High'][priority - 1]} priority</p>
      {voice && <p>{voiceExamples[voice.id] ?? voice.promise}</p>}
      {match_questions.map(item => <div key={item.question} className="border-t border-ink/15 pt-3">
        <p className="font-bold">{item.question}</p>
        <AnswerSummary item={item} />
      </div>)}
    </div>
  )
}
