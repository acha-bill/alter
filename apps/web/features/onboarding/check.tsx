'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, cx, ErrorState, Icon, Loading, Skeleton, TextArea } from '@/components'
import { useAgent, useCatalog, usePersonality, type Personality } from '@/features/agent/data'
import { useDraft } from '@/features/agent/draft'
import { SaveProblem } from '@/features/agent/look-panels'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { startingLook } from '@/features/agent/look'
import { whereText } from '@/features/agent/draft-summary'
import type { Draft } from './intention'
import { GuideStage } from './agent-stage'
import { finishStep, useKeepMe, useFinish, useFlow } from './flow'
import { Frame } from './frame'

type Answers = Schemas['Answers']
type Run = { started: boolean; answers: Answers }

/** An estimate, said as one. It can grow, because each question depends on the last. */
export function questionsLeft(answered: number, total: number): string {
  const left = total - answered
  return left <= 1 ? 'Last question' : `About ${left} questions left`
}

function FirstPlan({ questions }: { questions: () => void }) {
  const { me, go } = useFlow()
  const keep = useKeepMe()
  const client = useQueryClient()
  const { data: catalog } = useCatalog()
  const agent = useAgent()
  const result = usePersonality()
  const [idea, setIdea] = useDraft<Draft>(`${me.id}.intention`)
  const plan = idea?.draft
  const kind = catalog?.categories.find(item => item.id === plan?.category)
  const needsCity = Boolean(plan?.objective && !plan.remote_ok && !me.has_location)
  const start = useMutation({
    mutationFn: async (customize: boolean) => {
      // An empty check records no traits. Never replace answers on a return visit.
      if (!result.data) client.setQueryData(keys.personality, await call(api.PUT('/v1/personality', { body: { answers: [] } })))
      const next = await finishStep('personality')
      if (customize) return next
      if (!agent.data) {
        const body = { ...startingLook('warm_encourager', catalog!), name: 'Pip' }
        client.setQueryData(keys.agent, await call(api.PUT('/v1/agent', { body })))
      }
      const named = await finishStep('agent')
      if (named.onboarding_step === 'about' && named.area_label) return finishStep('about')
      return named
    },
    onSuccess: (next, customize) => { keep(next); go(customize ? 'personality' : next.onboarding_step === 'privacy' ? 'privacy' : 'about') },
  })
  const name = agent.data?.name ?? 'Pip'
  const ready = Boolean(catalog && agent.data !== undefined && result.data !== undefined)
  return (
    <Frame title={plan?.objective ? 'Here’s what I heard' : 'How should we get started?'}
      stage={<GuideStage says={needsCity ? `Should I look nearby or online, ${me.first_name}?` : `Nice to meet you, ${me.first_name}.`} />}
      footer={<div className="space-y-2">
        <SaveProblem message={start.error ? errorMessage(start.error) : undefined} />
        <Button size="lg" block disabled={!ready} busy={start.isPending} busyLabel="Getting ready" next={me.area_label ? 'Next, choose what I can share.' : 'Next, tell me one thing that matters to you.'} onClick={() => start.mutate(false)}>Continue with {name}</Button>
      </div>}>
      {agent.isError && <ErrorState error={agent.error} onRetry={() => void agent.refetch()} />}
      {idea?.text && <div className="mb-6 rounded-lg bg-paper p-5 shadow-clay ring-1 ring-ink/10">
        <p className="font-bold">{plan?.objective || idea.text}</p>
        {plan?.objective && <p className="mt-2 text-bark">{kind?.sensitive ? 'Requires separate permission' : kind?.label} · {needsCity ? 'Choose where to look' : me.has_location ? whereText(plan) : 'Online'}</p>}
        <Button variant="quiet" onClick={() => go('welcome')}>Edit my idea</Button>
        {needsCity && <Button variant="secondary" block onClick={() => setIdea({ ...idea, draft: { ...plan, remote_ok: true, max_distance_km: undefined } })}>Look online instead</Button>}
      </div>}
      <div className="space-y-3">
        <Button variant="secondary" block disabled={start.isPending} onClick={() => go('place')}>{me.area_label || me.has_location ? 'Change my area or languages' : 'Add my area or languages'}</Button>
        <Button variant="secondary" block disabled={start.isPending} onClick={questions} next="Optional. I’ll suggest a style based on your answers. Stop whenever you like.">Get to know me better</Button>
        <Button variant="quiet" block disabled={!ready || start.isPending} onClick={() => start.mutate(true)}>Choose a different personality, look or name</Button>
      </div>
    </Frame>
  )
}

export function Check() {
  const { me, go } = useFlow()
  const client = useQueryClient()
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

  if (!started) return <FirstPlan questions={() => setRun({ started: true, answers: [] })} />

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
        stage={<GuideStage says={next.data.reflection ?? "Thanks for spending a little time with me."} />}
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
    <Frame part={question.id} title={question.prompt} stage={<GuideStage says={next.data.reflection ?? (answered ? 'Let’s try a different one.' : 'Picture this. What feels most like you?')} />} onBack={back}>
      <p id="left" className="-mt-2 mb-4 text-bark">{questionsLeft(answered, expected_total)}. Skip any you like.</p>
      <ul className="grid gap-2.5" aria-describedby="left">
        {question.choices.map(({ id, label }) => (
          <li key={id}>
            <button
              type="button"
              disabled={save.isPending}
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
      <div className="mt-5 flex flex-wrap gap-2"><Button variant="quiet" disabled={save.isPending} onClick={() => answer(null)}>Skip this question</Button>
        {answers.some(answer => answer.choice !== null) && <Button variant="quiet" busy={save.isPending} onClick={() => save.mutate()}>Use my answers so far</Button>}
        <SaveProblem message={save.error ? errorMessage(save.error) : undefined} />
      </div>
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
      title={known ? result.name : 'I’m still getting to know you'}
      intro={known ? 'A working description from your answers, not a psychological assessment. Change anything that is wrong.' : 'I’ll stick to what you told me. You can choose the way I talk next.'}
      footer={
        <div className="space-y-3">
          <SaveProblem message={finish.error ? errorMessage(finish.error) : undefined} />
          <Button size="lg" block busy={finish.isPending} busyLabel="One moment" next={known ? 'I’ll suggest three styles based on your answers.' : 'I’ll show you three styles to try. There are 12 to choose from.'} onClick={() => finish.mutate()}>Meet your agent</Button>
        </div>
      }
    >
      <div className="space-y-9">
        <Summary result={result} />
        {result.evidence.length > 0 && (
          <section aria-labelledby="why">
            <h2 id="why" className="display text-[1.5rem]">{known ? 'What stood out to me' : 'What I heard from you'}</h2>
            <ul className="mt-3 space-y-4">
              {result.evidence.map(({ question, reflection }) => (
                <li key={question} className="border-l-3 border-dashed border-clay-400 pl-4">
                  <strong className="block leading-snug">{reflection}</strong>
                  <span className="mt-0.5 block text-[0.9375rem] leading-snug text-bark">{question}</span>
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
