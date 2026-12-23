'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, cx, ErrorState, Icon, Loading, Skeleton, TextArea } from '@/components'
import { useCatalog, type Personality } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { SaveProblem } from '@/features/agent/look-panels'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useFinish, useFlow } from './flow'
import { Frame } from './frame'

type Answers = Schemas['Answers']
type Run = { started: boolean; answers: Answers }

/** An estimate, said as one. It can grow, because each question depends on the last. */
export function questionsLeft(answered: number, total: number): string {
  const left = total - answered
  return left <= 1 ? 'Last question' : `About ${left} questions left`
}

export function Check() {
  const { me, go } = useFlow()
  const client = useQueryClient()
  const { data: catalog } = useCatalog()
  const [run, setRun] = useDraft<Run>(`${me.id}.check`)
  /** The answer being corrected after Back, shown as chosen until another is tapped. */
  const [earlier, setEarlier] = useState<{ question: string; choice: string | null }>()
  const answers = run?.answers ?? []
  const started = run?.started ?? false

  const next = useQuery({
    queryKey: [...keys.personality, 'next', answers],
    enabled: started,
    staleTime: Infinity,
    queryFn: ({ signal }) => call(api.POST('/v1/personality/next', { body: { answers }, signal })),
  })
  const save = useMutation({
    mutationFn: () => call(api.PUT('/v1/personality', { body: { answers } })),
    onSuccess: (result) => {
      client.setQueryData(keys.personality, result)
      setRun(null)
      go('result')
    },
  })

  if (!started) {
    const check = catalog?.personality_check
    return (
      <Frame
        title="How do you like to be with people?"
        intro={check?.intro ?? 'A few everyday situations. There are no right answers and you can skip any of them.'}
        footer={<Button size="lg" block next="You can go back and change any answer." onClick={() => setRun({ started: true, answers: [] })}>Start the questions</Button>}
      >
        {check && <p>{check.next}</p>}
      </Frame>
    )
  }

  const back = () => {
    if (!answers.length) return setRun(null)
    const last = answers.at(-1)!
    setEarlier({ question: last.question, choice: last.choice })
    setRun({ started: true, answers: answers.slice(0, -1) })
  }

  if (next.isError) {
    return (
      <Frame part="problem" title="The next question did not load" onBack={back}>
        <ErrorState error={next.error} onRetry={() => void next.refetch()} />
        <div className="flex justify-center"><Button variant="quiet" onClick={() => setRun({ started: true, answers: [] })}>Start the questions again</Button></div>
      </Frame>
    )
  }
  if (!next.data) {
    return (
      <Frame part={answers.length} title={<Skeleton className="h-20" />} onBack={back}>
        <Loading label="Choosing your next question" className="space-y-3">{[0, 1, 2, 3].map((n) => <Skeleton key={n} className="h-16" />)}</Loading>
      </Frame>
    )
  }

  const { question, answered, expected_total } = next.data
  if (!question) {
    const skipped = answers.filter(({ choice }) => choice === null).length
    return (
      <Frame
        part="done"
        title="That was the last question"
        intro={skipped ? `You answered ${answers.length - skipped} and skipped ${skipped}. We do not guess the ones you skipped.` : 'Thank you. You can still go back and change an answer.'}
        onBack={back}
        footer={
          <div className="space-y-3">
            <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
            <Button size="lg" block busy={save.isPending} busyLabel="Reading your answers" next="Saves your answers and shows what they say about you. You can edit it." onClick={() => save.mutate()}>See my result</Button>
          </div>
        }
      />
    )
  }

  const answer = (choice: string | null) => {
    setEarlier(undefined)
    setRun({ started: true, answers: [...answers, { question: question.id, choice }] })
  }
  const chosen = earlier?.question === question.id ? earlier.choice : undefined
  return (
    <Frame part={question.id} title={question.prompt} intro={question.helper} onBack={back}>
      <p id="left" className="-mt-2 mb-4 text-bark">{questionsLeft(answered, expected_total)}. Tap the answer closest to you.</p>
      <ul className="grid gap-2.5" aria-describedby="left">
        {question.choices.map(({ id, label }) => (
          <li key={id}>
            <button
              type="button"
              onClick={() => answer(id)}
              className={cx(
                'flex min-h-15 w-full items-center gap-3 rounded-lg px-4.5 py-3.5 text-left leading-snug font-bold shadow-clay ring-1 transition-[transform,background-color] duration-200 ease-settle active:scale-[0.985]',
                chosen === id ? 'stitched bg-moss-700 text-paper ring-moss-800' : 'bg-paper ring-ink/12 hover:bg-white active:bg-moss-700 active:text-paper',
              )}
            >
              <span className="flex-1">{label}</span>
              {chosen === id ? <><Icon name="check" size={20} /><span className="sr-only">Your answer before</span></> : <Icon name="forward" size={18} className="opacity-35" />}
            </button>
          </li>
        ))}
      </ul>
      <div className="mt-5"><Button variant="quiet" onClick={() => answer(null)} next="We will not guess an answer for you.">Skip this question</Button></div>
    </Frame>
  )
}

export function Result({ result }: { result: Personality }) {
  const { me, go } = useFlow()
  const [, setRun] = useDraft<Run>(`${me.id}.check`)
  const finish = useFinish('personality', 'personality')
  const known = result.enough_information
  return (
    <Frame
      title={known ? result.name : 'We are still getting to know you'}
      intro={known ? 'A working description from your answers, not a psychological assessment. Change anything that is wrong.' : 'You skipped enough questions that we would only be guessing. That is fine: your agent learns as you talk to it.'}
      footer={
        <div className="space-y-3">
          <SaveProblem message={finish.error ? errorMessage(finish.error) : undefined} />
          <Button size="lg" block busy={finish.isPending} busyLabel="One moment" next={known ? 'We suggest three personalities that suit these answers.' : 'We suggest three easy ones to start with. You can choose any of the 12.'} onClick={() => finish.mutate()}>Meet your agent</Button>
        </div>
      }
    >
      <div className="space-y-9">
        <Summary result={result} />
        {result.evidence.length > 0 && (
          <section aria-labelledby="why">
            <h2 id="why" className="display text-[1.5rem]">{known ? 'Why we say this' : 'What you did tell us'}</h2>
            <ul className="mt-3 space-y-4">
              {result.evidence.map(({ question, reflection }) => (
                <li key={question} className="border-l-3 border-dashed border-clay-400 pl-4">
                  <strong className="block leading-snug">{reflection}</strong>
                  <span className="mt-0.5 block text-[0.9375rem] leading-snug text-bark">You were asked: {question}</span>
                </li>
              ))}
            </ul>
          </section>
        )}
        {known && (
          <section aria-labelledby="helps">
            <h2 id="helps" className="display text-[1.5rem]">What this means for your agent</h2>
            {result.strengths.length > 0 && <p className="mt-3"><strong>You bring:</strong> {result.strengths.map((line) => line.charAt(0).toLowerCase() + line.slice(1)).join('; ')}.</p>}
            {result.watch_for && <p className="mt-2"><strong>Worth noticing:</strong> {result.watch_for}</p>}
            {result.companion_help && <p className="mt-2"><strong>Where it helps:</strong> {result.companion_help}</p>}
          </section>
        )}
        <Button variant="secondary" onClick={() => { setRun({ started: true, answers: [] }); go('check') }} next="Your result stays until you finish the new questions.">{known ? 'Answer the questions again' : 'Answer the questions after all'}</Button>
      </div>
    </Frame>
  )
}

function Summary({ result }: { result: Personality }) {
  const client = useQueryClient()
  const { me } = useFlow()
  const [text, setText] = useDraft<string>(`${me.id}.summary`)
  const save = useMutation({
    mutationFn: (summary: string | null) => call(api.PATCH('/v1/personality', { body: { summary } })),
    onSuccess: (saved) => {
      client.setQueryData(keys.personality, saved)
      setText(null)
    },
  })
  if (text === null) {
    return (
      <section aria-label="Your description">
        <p className="text-[1.25rem] leading-snug">{result.summary}</p>
        <div className="mt-4 flex flex-wrap gap-2.5">
          <Button variant="secondary" onClick={() => setText(result.summary)}>{result.enough_information ? 'Change this description' : 'Write your own description'}</Button>
          {result.edited && <Button variant="quiet" busy={save.isPending} onClick={() => save.mutate(null)}>Go back to the original</Button>}
        </div>
        {result.edited && <p className="mt-3 text-[0.9375rem] text-bark">These are your words now.</p>}
        <SaveProblem className="mt-3" message={save.error ? errorMessage(save.error) : undefined} />
      </section>
    )
  }
  return (
    <section aria-label="Your description" className="space-y-4">
      <TextArea label="Describe yourself in your own words" hint="Private: only your agent reads this." rows={6} maxLength={600} value={text} onChange={(event) => setText(event.target.value)} />
      <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
      <div className="flex flex-wrap gap-2.5">
        <Button busy={save.isPending} busyLabel="Saving" disabled={!text.trim()} onClick={() => save.mutate(text.trim())}>Save my description</Button>
        <Button variant="quiet" onClick={() => { save.reset(); setText(null) }}>Leave it as it was</Button>
      </div>
    </section>
  )
}
