'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Button, ChoiceGroup, ErrorState, Icon, Loading, Skeleton, TextArea, TextField } from '@/components'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { useCatalog, useMyAgent, type Category, type IntentionInput, type MyAgent, type Slot } from './api'
import { DatingOptIn } from './dating-opt-in'
import { AgentSays, PlaceWindow, Problem, Subpage } from './parts'
import { list, slots } from './words'

type Parsed = Schemas['ParsedIntention']
type Question = NonNullable<Parsed['question']>
type Step =
  | { at: 'choose' }
  | { at: 'describe'; category: string }
  | { at: 'question'; draft: IntentionInput; question: Question; understood: boolean }
  | { at: 'dating'; then: Step }
  /** Everything is answered. `draft` only has to be stored. */
  | { at: 'ready'; draft: IntentionInput }

const FLEXIBLE = 'My times are flexible'
const SKIP = 'No preference'

export function NewIntentionScreen({ category }: { category?: string }) {
  const catalog = useCatalog()
  const known = catalog.data?.categories.find(({ id }) => id === category)
  return (
    <Subpage back="/intentions" backLabel="Leave without saving" wide>
      {catalog.isPending ? (
        <Loading label="Loading the choices" className="grid grid-cols-2 gap-4 sm:grid-cols-3">
          {Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-32 rounded-xl" />)}
        </Loading>
      ) : !catalog.data ? (
        <ErrorState error={catalog.error} onRetry={() => void catalog.refetch()} />
      ) : (
        <Flow categories={catalog.data.categories} first={known} />
      )}
    </Subpage>
  )
}

function Flow({ categories, first }: { categories: Category[]; first?: Category }) {
  const router = useRouter()
  const queries = useQueryClient()
  const agent = useMyAgent()
  const { data: me } = useMe()
  const dating = categories.find(({ id }) => id === 'dating')
  const guard = (step: Step, category?: string | null): Step => (category === 'dating' && !me?.dating_opt_in ? { at: 'dating', then: step } : step)
  const [path, setPath] = useState<Step[]>(() => [{ at: 'choose' }, ...(first ? [guard({ at: 'describe', category: first.id }, first.id)] : [])])
  const [text, setText] = useState('')
  const step = path.at(-1)!
  const go = (next: Step) => setPath((steps) => [...steps, next])
  const back = () => {
    parse.reset()
    create.reset()
    setPath((steps) => steps.slice(0, -1))
  }

  const create = useMutation({
    mutationFn: (draft: IntentionInput) => {
      const said = text.trim().replace(/\s+/g, ' ')
      return call(api.POST('/v1/intentions', { body: { ...draft, category: draft.category || 'general', objective: draft.objective || said.slice(0, 200) } }))
    },
    onSuccess: (intention) => {
      queries.setQueryData([...keys.intentions, intention.id], intention)
      void queries.invalidateQueries({ queryKey: keys.intentions })
      router.replace(`/intentions/${intention.id}`)
    },
  })

  function finish(draft: IntentionInput) {
    go({ at: 'ready', draft })
    create.mutate(draft)
  }

  const parse = useMutation({
    mutationFn: async ({ say, draft, times }: { say: string; draft?: IntentionInput; times?: Slot[] }): Promise<Parsed> => {
      const parsed = await call(api.POST('/v1/intentions/parse', { body: { text: say, draft } }))
      if (!times) return parsed
      // Tapped times are exact, so they win over how the sentence was read.
      return { ...parsed, draft: { ...parsed.draft, availability: times }, question: parsed.question?.field === 'availability' ? null : parsed.question }
    },
    onSuccess: ({ draft, question, understood }) => {
      if (question) return go(guard({ at: 'question', draft, question, understood }, draft.category))
      const ready = guard({ at: 'ready', draft }, draft.category)
      if (ready.at === 'ready') finish(draft)
      else go(ready)
    },
  })

  // Moves focus to the new question, so a keyboard or screen reader continues there.
  const top = useRef<HTMLDivElement>(null)
  const depth = path.length
  const started = useRef(depth)
  useEffect(() => {
    if (depth === started.current) return
    started.current = depth
    top.current?.focus({ preventScroll: true })
    window.scrollTo({ top: 0 })
  }, [depth])

  const category = 'category' in step ? categories.find(({ id }) => id === step.category) : undefined
  return (
    <div ref={top} tabIndex={-1} className="outline-none">
      {step.at === 'choose' && (
        <Choose
          agent={agent}
          categories={categories}
          datingOn={me?.dating_opt_in ?? false}
          text={text}
          onText={setText}
          busy={parse.isPending}
          error={parse.error}
          onSay={() => parse.mutate({ say: text })}
          onCategory={(id) => go(guard({ at: 'describe', category: id }, id))}
        />
      )}
      {step.at === 'describe' && category && (
        <Describe
          agent={agent}
          category={category}
          text={text}
          onText={setText}
          busy={parse.isPending}
          error={parse.error}
          onSay={() => parse.mutate({ say: text, draft: { category: category.id } })}
          onBack={back}
        />
      )}
      {step.at === 'question' && (
        <Ask
          key={depth}
          agent={agent}
          step={step}
          busy={parse.isPending || create.isPending}
          error={parse.error ?? create.error}
          onAnswer={(say, times) => parse.mutate({ say, draft: step.draft, times })}
          onEnough={() => finish(step.draft)}
          onBack={back}
        />
      )}
      {step.at === 'dating' && (
        <div className="max-w-3xl">
          <DatingOptIn
            notice={dating?.notice}
            onCancel={back}
            onDone={() => {
              setPath((steps) => [...steps.slice(0, -1), step.then])
              if (step.then.at === 'ready') create.mutate(step.then.draft)
            }}
          />
        </div>
      )}
      {step.at === 'ready' && (
        <div className="max-w-2xl space-y-5 pt-4">
          {create.isError ? (
            <>
              <h1 className="display text-[2.125rem]">Your summary was not saved</h1>
              <Problem>{errorMessage(create.error)}</Problem>
              <div className="flex flex-wrap gap-3">
                <Button onClick={() => create.mutate(step.draft)}>Try again</Button>
                <Button variant="secondary" onClick={back}>Go back one step</Button>
              </div>
            </>
          ) : (
            <>
              <h1 className="sr-only">Writing your summary</h1>
              <AgentSays agent={agent} figure live>I am writing down what I understood, so you can check it before I go anywhere.</AgentSays>
            </>
          )}
        </div>
      )}
    </div>
  )
}

type SayProps = { agent: MyAgent; text: string; onText: (text: string) => void; busy: boolean; error: unknown; onSay: () => void }

function SayForm({ label, hint, text, onText, busy, error, onSay }: Omit<SayProps, 'agent'> & { label: string; hint: string }) {
  const [tried, setTried] = useState(false)
  const short = text.trim().length < 3
  function submit(event: FormEvent) {
    event.preventDefault()
    setTried(true)
    if (!short && !busy) onSay()
  }
  return (
    <form onSubmit={submit} noValidate className="space-y-5">
      <TextArea label={label} hint={hint} rows={3} maxLength={1000} value={text} onChange={(event) => onText(event.target.value)} error={tried && short && 'Write a few words first, or choose from the examples.'} />
      {Boolean(error) && <Problem>{errorMessage(error)}</Problem>}
      <Button type="submit" size="lg" busy={busy} busyLabel="Reading it" next="I ask about anything that is missing. Nobody is contacted yet.">Continue</Button>
    </form>
  )
}

function Choose({ agent, categories, datingOn, onCategory, ...say }: SayProps & { categories: Category[]; datingOn: boolean; onCategory: (id: string) => void }) {
  return (
    <>
      <div className="grid gap-x-12 gap-y-4 lg:grid-cols-[1fr_1.1fr] lg:items-end">
        <div>
          <h1 className="display mt-2 text-[2.375rem] sm:text-[3.25rem]">Who should I look for?</h1>
          <AgentSays agent={agent} figure className="mt-5">Tell me the way you would tell a friend. I will ask about the rest.</AgentSays>
        </div>
        <SayForm {...say} label="In your own words" hint="For example: a relaxed beginner to play tennis with on Saturday mornings." />
      </div>
      <section aria-labelledby="kinds" className="mt-12">
        <h2 id="kinds" className="display text-[1.75rem]">Or start with what it is for</h2>
        <p className="mt-1.5 text-bark">Tap one to see examples.</p>
        <ul className="mt-5 grid grid-cols-[repeat(auto-fit,minmax(min(100%,8rem),1fr))] gap-3 sm:grid-cols-2 sm:gap-4 md:grid-cols-3 lg:grid-cols-4">
          {categories.map((category) => (
            <li key={category.id}>
              <button
                type="button"
                onClick={() => onCategory(category.id)}
                className="flex h-full w-full flex-col items-start gap-3 rounded-xl bg-paper p-4 text-left shadow-clay ring-1 ring-ink/8 transition-transform duration-200 ease-settle hover:-translate-y-0.5 hover:bg-white active:scale-[0.985]"
              >
                <span className="flex w-full flex-wrap items-start justify-between gap-2">
                  <PlaceWindow district={category.district} size={64} />
                  {category.sensitive && (
                    <span className="inline-flex items-center gap-1 rounded-full bg-oat px-2.5 py-1 text-[0.8125rem] leading-tight font-bold"><Icon name={datingOn ? 'check' : 'lock'} size={14} />{datingOn ? 'On' : 'Off'}</span>
                  )}
                </span>
                <span className="block w-full">
                  <span className="block leading-tight font-bold">{category.label}</span>
                  <span className="mt-1 block text-[0.9375rem] leading-snug text-bark max-sm:hidden">{category.description}</span>
                </span>
              </button>
            </li>
          ))}
        </ul>
      </section>
    </>
  )
}

function Describe({ agent, category, onBack, ...say }: SayProps & { category: Category; onBack: () => void }) {
  return (
    <div className="max-w-3xl">
      <div className="mt-2 flex items-center gap-4">
        <PlaceWindow district={category.district} size={76} />
        <h1 className="display text-[2.125rem] sm:text-[2.75rem]">{category.label}</h1>
      </div>
      <AgentSays agent={agent} className="my-6">{category.description} What do you have in mind?</AgentSays>
      <SayForm {...say} label="What you would like" hint="A sentence is enough. The more you say, the less I ask." />
      <section aria-labelledby="examples" className="mt-9">
        <h2 id="examples" className="font-bold">Start from an example</h2>
        <p className="mt-1 mb-3 text-[0.9375rem] text-bark">Tapping one writes it in the box above, where you can change it.</p>
        <ul className="space-y-2.5">
          {category.examples.map((example) => (
            <li key={example}>
              <button type="button" aria-pressed={say.text === example} onClick={() => say.onText(example)} className={answerLook}>
                <Icon name="plus" size={19} className="shrink-0 text-clay-600" />
                {example}
              </button>
            </li>
          ))}
        </ul>
      </section>
      <Button variant="quiet" className="mt-6 -ml-3" icon="back" onClick={onBack}>Choose something else</Button>
    </div>
  )
}

const answerLook =
  'flex min-h-13 w-full items-center gap-3 rounded-lg bg-paper px-4.5 py-3 text-left leading-snug font-bold shadow-clay ring-1 ring-ink/12 transition-transform duration-200 ease-settle hover:bg-white active:scale-[0.985] aria-disabled:opacity-60 aria-pressed:ring-2 aria-pressed:ring-moss-600'

function Ask({ agent, step: { question, understood }, busy, error, onAnswer, onEnough, onBack }: {
  agent: MyAgent
  step: Extract<Step, { at: 'question' }>
  busy: boolean
  error: unknown
  onAnswer: (say: string, times?: Slot[]) => void
  onEnough: () => void
  onBack: () => void
}) {
  const [own, setOwn] = useState('')
  const times = question.field === 'availability'
  const needed = question.field === 'category'
  const answer = (say: string) => !busy && onAnswer(say)
  return (
    <div className="max-w-3xl">
      <h1 className="sr-only">A question about what you want</h1>
      <AgentSays agent={agent} figure className="mt-2">
        {!understood && !needed && <span className="mb-1 block text-base text-bark">I did not quite follow that, so let me ask.</span>}
        <span className="display block text-[1.625rem] sm:text-[2rem]">{question.text}</span>
      </AgentSays>
      <div className="space-y-6">
        {times ? (
          <Times busy={busy} onAnswer={onAnswer} />
        ) : (
          question.choices.length > 0 && (
            <div>
              <p className="mb-3 text-[0.9375rem] text-bark">Tap an answer to go on.</p>
              <ul className="grid gap-2.5 sm:grid-cols-2">
                {question.choices.map(({ label, value }) => (
                  <li key={value}><button type="button" aria-disabled={busy || undefined} onClick={() => answer(value)} className={answerLook}>{label}</button></li>
                ))}
              </ul>
            </div>
          )
        )}
        <form
          noValidate
          className="flex flex-col gap-3 sm:flex-row sm:items-end"
          onSubmit={(event) => {
            event.preventDefault()
            if (own.trim()) answer(own.trim())
          }}
        >
          <TextField className="flex-1" label="Or answer in your own words" optional maxLength={300} value={own} onChange={(event) => setOwn(event.target.value)} />
          <Button type="submit" variant="secondary" className="sm:h-14" disabled={!own.trim()} busy={busy && Boolean(own.trim())} busyLabel="Reading it">Use this answer</Button>
        </form>
        {Boolean(error) && <Problem>{errorMessage(error)}</Problem>}
        <p role="status" className="sr-only">{busy ? 'Reading your answer' : ''}</p>
        <div className="flex flex-wrap gap-x-2 gap-y-1 border-t-2 border-dashed border-ink/15 pt-4">
          <Button variant="quiet" icon="back" onClick={onBack}>Go back one step</Button>
          {!needed && !times && <Button variant="quiet" onClick={() => answer(SKIP)}>It does not matter to me</Button>}
          {!needed && <Button variant="quiet" onClick={onEnough}>Skip the questions and show the summary</Button>}
        </div>
      </div>
    </div>
  )
}

function Times({ busy, onAnswer }: { busy: boolean; onAnswer: (say: string, times: Slot[]) => void }) {
  const [chosen, setChosen] = useState<Slot[]>([])
  return (
    <div className="space-y-5">
      <ChoiceGroup multiple layout="wrap" legend="Times you are usually free" hint="Tap all that apply." value={chosen} onChange={setChosen} options={slots} />
      <div className="flex flex-wrap gap-3">
        <Button disabled={!chosen.length} busy={busy && chosen.length > 0} busyLabel="Noting it" onClick={() => onAnswer(list(slots.filter(({ value }) => chosen.includes(value)).map(({ label }) => label)), chosen)}>Use these times</Button>
        <Button variant="secondary" disabled={chosen.length > 0} onClick={() => !busy && onAnswer(FLEXIBLE, [])}>Any time is fine</Button>
      </div>
    </div>
  )
}
