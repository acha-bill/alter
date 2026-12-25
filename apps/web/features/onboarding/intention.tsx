'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { Avatar, Banner, Button, ChoiceGroup, cx, ErrorState, Icon, Loading, Skeleton, TextArea, type IconName } from '@/components'
import { useAgent, type Catalog } from '@/features/agent/data'
import type { IntentionInput } from '@/features/agent/draft-summary'
import { needsReview } from '@/features/intentions/approach'
import { SaveProblem } from '@/features/agent/look-panels'
import { startIntention } from '@/features/agent/start-intention'
import { sendInvite } from '@/features/links/api'
import { answers } from '@/features/links/starting-goal'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { placeOf, widerAreas } from '@/lib/place'
import { useDetails } from './about'
import { AgentStage } from './agent-stage'
import { useArea } from './basics'
import { Chips } from './chips'
import { CityPicker } from './city'
import { INTERESTS } from './facts'
import { asksAbout, editable, parseGoal, saveGoal } from './goal'
import { finishStep, useFlow } from './flow'
import { Frame } from './frame'
import { describePlan, districtName } from './plan'

type Question = Schemas['ParsedIntention']['question']
export type Draft = {
  part: 'skip' | 'describe' | 'review'
  category?: string
  text: string
  draft?: IntentionInput
  question?: Question
  understood?: boolean
  /** Set once the search exists on the server, so a retry never makes a second one. */
  id?: string
  /** Where the server says the agent will go for this goal. */
  district?: string
}
export type Started = { objective: string; district?: string; /** Whose agent it goes to first. */ to?: string }

/** The plan to approve. Every choice already has a default, so sending the agent out is one tap. */
export function FirstIntention({ catalog, onStarted }: { catalog: Catalog; onStarted: (started: Started) => void }) {
  const { me, go, goal: held, writeGoal: setDraft, invite } = useFlow()
  const { data: agent } = useAgent()
  const client = useQueryClient()
  const list = useQuery({ queryKey: [...keys.intentions, 'onboarding'], queryFn: ({ signal }) => call(api.GET('/v1/intentions', { signal })) })
  const details = useDetails()
  const move = useArea()
  const [section, setSection] = useState<'where' | 'you' | 'plan' | null>(null)
  const name = agent?.name ?? 'Pip'
  // A search saved on another device, or before a reload, is picked up again.
  const saved = list.data?.items.find(({ status }) => status === 'draft')
  const running = list.data?.items.find(({ status }) => status === 'active' || status === 'needs_input' || status === 'paused')
  const state: Draft = held ?? (saved ? { part: 'review', text: '', draft: editable(saved), id: saved.id, district: saved.district, understood: true } : { part: 'skip', text: '' })
  const category = catalog.categories.find(({ id }) => id === (state.draft?.category ?? state.category))

  const to = answers(invite, state.draft?.category) ? invite!.first_name : undefined

  const parse = useMutation({
    // Saved at once, so the place named in the plan is the one the agent will really go to.
    mutationFn: async (text: string) => saveGoal(await parseGoal(state, text, true)),
    onSuccess: next => {
      setDraft(next)
      if (next.understood) setSection(null)
    },
  })
  const done = async (started: Started) => {
    await finishStep('intention', !started.objective)
    setDraft(null)
    onStarted(started)
  }
  const start = useMutation({
    mutationFn: async () => {
      if (state.part === 'skip') return done({ objective: '' })
      await details.save()
      const saved = await saveGoal(state)
      setDraft(saved)
      const id = saved.id!
      const started = to ? await sendInvite(id) : await startIntention(id)
      await done({ objective: started.objective ?? '', district: started.district ?? category?.district, to })
    },
    onSettled: () => void client.invalidateQueries({ queryKey: keys.intentions }),
  })
  // The sharing screen lists what is saved, so what was just tapped has to be there.
  const sharing = useMutation({ mutationFn: details.save, onSuccess: () => go('privacy') })
  const resume = useMutation({ mutationFn: () => done({ objective: running!.objective ?? '', district: running!.district ?? catalog.categories.find(({ id }) => id === running!.category)?.district }) })

  const district = catalog.districts.find(({ id }) => id === (state.district ?? category?.district))
  const planIntro = to
    ? `I’d talk to ${to}’s agent first. How does this sound?`
    : category?.sensitive
    ? 'I’ll look privately for someone who’s also seeking a relationship. How does this sound?'
    : `I’d head to ${districtName(district?.name)} first. How does this sound?`
  const stage = <AgentStage compact says={state.part === 'review' && category ? planIntro : 'Who would you like me to look for on the map?'} />
  if (list.isError && !list.data) return <Frame title="Your first search" stage={stage}><ErrorState error={list.error} onRetry={() => void list.refetch()} /></Frame>
  if (!list.data || !agent) return <Frame title="Your first search" stage={stage}><Loading label="Loading" className="space-y-3"><Skeleton className="h-28" /><Skeleton className="h-28" /></Loading></Frame>

  if (running) {
    return (
      <Frame
        part="running" title={`${name} already has something to look for`} stage={stage}
        footer={
          <div className="space-y-3">
            <SaveProblem message={resume.error ? errorMessage(resume.error) : undefined} />
            <Button size="lg" block busy={resume.isPending} busyLabel="One moment" onClick={() => resume.mutate()}>Finish and go to the World</Button>
          </div>
        }
      >
        <p className="text-lg">{describePlan(running, placeOf(me))}</p>
      </Frame>
    )
  }

  if (state.part === 'skip') return (
    <Frame title="Your agent is ready" inlineFooter stage={<AgentStage says="You can give me a goal whenever you’re ready." />}
      footer={<div className="space-y-3">
        <SaveProblem message={start.error ? errorMessage(start.error) : undefined} />
        <Button size="lg" block busy={start.isPending} busyLabel="Finishing" onClick={() => start.mutate()}>Finish without a search</Button>
      </div>}>
      <p>{name} won’t start a search yet. You can add your first goal whenever you like.</p>
      <div className="mt-5 flex flex-wrap gap-2">
        <Button variant="secondary" onClick={() => go('criteria')}>Choose a goal now</Button>
        <Button variant="quiet" onClick={() => go('look')}>Change {name}’s name or look</Button>
      </div>
    </Frame>
  )

  const { draft = {}, understood } = state
  // Compatibility has its own step, so only a question about the plan itself is asked here.
  const ask = asksAbout(state.question) === 'plan' ? state.question : undefined
  const complete = Boolean(draft.category && draft.objective)
  const invalid = needsReview(draft)
  const place = placeOf(me)
  const needsPlace = complete && !place && !draft.remote_ok
  const chosen = draft.match_questions?.length ?? 0
  const facts = details.now.interests.length
  const mentioned = (draft.topics ?? []).map(topicWord)
  const area = !place ? '' : place.wide ? `Anywhere in ${place.name}` : `Within ${draft.max_distance_km ?? 25} km of ${place.name}`
  // They can be somewhere this distance or area does not promise, so it is said before choosing.
  const wider = place && widerAreas(place)
  const lookOnline = (remote_ok: boolean) => setDraft({ ...state, draft: { ...draft, remote_ok } })
  const toggle = (id: NonNullable<typeof section>) => setSection(section === id ? null : id)
  return (
    <Frame
      part="review" title={complete ? 'Here’s my plan' : 'One quick question'} stage={stage} stageHeight="compact"
      footer={complete && !needsPlace ? (
        <div className="space-y-2">
          {invalid && <SaveProblem message="Finish or remove your incomplete question first." />}
          <SaveProblem message={start.error ? errorMessage(start.error) : undefined} />
          <Button size="lg" block busy={start.isPending} busyLabel={`Sending ${name} out`} disabled={parse.isPending || invalid} onClick={() => start.mutate()}>{to ? `Send ${name} to ${to}’s agent` : `Send ${name} out`}</Button>
        </div>
      ) : undefined}
    >
      <div className="space-y-5">
        {complete && <p aria-live="polite" className="text-[1.1875rem] leading-relaxed text-ink">{to && <><strong>First I’ll talk to {to}’s agent</strong> and see if you’re a good fit.{invite!.state === 'paused' && ` ${to} has paused this for now, so I’ll wait until it’s back.`}<br className="mb-2" /></>}{describePlan(draft, place)}</p>}
        {complete && invite && !to && <Banner title={`This isn’t what ${invite.first_name} is looking for`}>It’s a different kind of goal now, so I won’t contact {invite.first_name}’s agent.</Banner>}
        {understood === false && <Banner tone="warning" title={complete ? 'That did not change the plan' : `${name} is not sure what you mean yet`}>{!ask ? 'Say it another way.' : complete ? 'Say it another way, or tap one of the answers.' : 'Answer the question, or go back and say it another way.'}</Banner>}
        {parse.error && <SaveProblem message={errorMessage(parse.error)} />}
        {needsPlace && <section aria-labelledby="where" className="space-y-3 rounded-lg bg-paper p-4 shadow-clay ring-1 ring-ink/10 sm:p-5">
          <h2 id="where" className="font-bold">Where should I look?</h2>
          {me.area_label && <p className="text-[0.9375rem] leading-snug text-bark">More than one place is called {me.area_label}. Choose yours from the list, or let me look online.</p>}
          <CityPicker needed key={me.area_label} value="" onChange={label => move.mutate(label)} />
          <SaveProblem message={move.error ? errorMessage(move.error) : undefined} />
          <Button block variant="secondary" onClick={() => lookOnline(true)}>Look online instead</Button>
        </section>}
        {/* One thing at a time: nothing else matters until there is somewhere to look. */}
        {ask && !needsPlace && <Ask key={ask.text} question={ask} busy={parse.isPending} optional={complete} onAnswer={(value) => parse.mutate(value)} />}

        {complete && !needsPlace && <section aria-labelledby="refine">
          <h2 id="refine" className="mb-2 font-bold">Make it yours <span className="font-normal text-bark">(optional)</span></h2>
          <div className="divide-y divide-ink/10 overflow-hidden rounded-lg bg-paper shadow-clay ring-1 ring-ink/10">
            <Row icon="world" title="Where I look" open={section === 'where'} onClick={() => toggle('where')}
              note={!place ? 'Online. You can choose a place instead' : draft.remote_ok ? `${area}, or online` : area} />
            {section === 'where' && <div className="space-y-3 px-4 py-4">
              {place ? <>
                <ChoiceGroup legend="Where should I look?" value={draft.remote_ok ? 'online' : 'nearby'} onChange={value => lookOnline(value === 'online')} options={[
                  { value: 'nearby', label: place.wide ? `Only in ${place.name}` : 'Nearby only', description: `${area}.${wider ? ` I may also bring you someone who looks across all of ${wider}.` : ''}` },
                  { value: 'online', label: place.wide ? `In ${place.name} or online` : 'Nearby or online', description: 'I also look for people who live farther away and would meet online.' },
                ]} />
                <Button variant="quiet" className="-ml-3" onClick={() => go('place')}>Change or remove {place.name}</Button>
              </> : <>
                <p className="text-[0.9375rem] leading-snug text-bark">Choose a city, province or country and I’ll look there instead of online.</p>
                <CityPicker needed value="" onChange={label => move.mutate(label, { onSuccess: () => lookOnline(false) })} />
                <SaveProblem message={move.error ? errorMessage(move.error) : undefined} />
              </>}
            </div>}
            <Row icon="check" title="Compatibility" onClick={() => go('match')}
              note={invalid ? 'Finish or remove the question you started' : chosen ? `${chosen} ${chosen === 1 ? 'question' : 'questions'} I’ll check for you` : 'No questions yet. Choose some or write your own'} />
            <Row icon="settings" title="Change the plan" note="Say it in your own words" open={section === 'plan'} onClick={() => toggle('plan')} />
            {section === 'plan' && <div className="px-4 py-4">
              <Refine key={draft.description} name={name} busy={parse.isPending} onChange={(value) => parse.mutate(value)} />
            </div>}
            <Row icon="agent" title="Tap what’s true about you" note={facts ? `${facts} ${facts === 1 ? 'detail' : 'details'} other agents may hear` : 'It helps me spot common ground'} open={section === 'you'} onClick={() => toggle('you')} />
            {section === 'you' && <div className="space-y-5 px-4 py-4">
              {details.memories.data ? <>
                <Chips compact legend="Things you enjoy" suggestions={[...new Set([...mentioned, ...INTERESTS])]} value={details.now.interests}
                  onChange={interests => details.setDraft({ interests })} max={12} addLabel="Something else you enjoy"
                  hint="Tap to add. I may mention these to other agents. You can change that in Settings." />
                <Button variant="quiet" className="-ml-3" onClick={() => go('about')}>Add a photo or a line about you</Button>
              </> : details.memories.isError ? <ErrorState error={details.memories.error} onRetry={() => void details.memories.refetch()} /> : <Skeleton className="h-24" />}
            </div>}
            <Row icon="agent" media={<Avatar avatar={agent.avatar_id} accent={agent.accent} crop="portrait" size={40} />} title={`Change ${name}’s name or look`} note="Only the way it appears" onClick={() => go('look')} />
            <Row icon="lock" title="Choose what I may share" note="Your answers and email stay private" busy={sharing.isPending} onClick={() => sharing.mutate()} />
          </div>
          <SaveProblem className="mt-3" message={sharing.error ? errorMessage(sharing.error) : undefined} />
        </section>}
      </div>
    </Frame>
  )
}

/** One optional refinement. It opens in place, or on its own screen when it needs the room. */
export function Row({ icon, media, title, note, open, busy, onClick }: { icon: IconName; media?: ReactNode; title: string; note: string; open?: boolean; busy?: boolean; onClick: () => void }) {
  return (
    <button type="button" aria-expanded={open} disabled={busy} onClick={onClick} // Room for the action that stays at the bottom, so it never covers a row that has focus.
      className="flex min-h-16 w-full scroll-mb-28 items-center gap-3 px-4 py-2.5 text-left leading-snug hover:bg-white disabled:opacity-60">
      {media ?? <span aria-hidden="true" className="grid size-10 shrink-0 place-items-center rounded-full bg-moss-100 text-moss-800"><Icon name={icon} size={20} /></span>}
      <span className="min-w-0 flex-1">
        <span className="block font-bold">{title}</span>
        <span className="block text-[0.9375rem] text-bark">{note}</span>
      </span>
      <Icon name="forward" size={18} className={cx('shrink-0 text-bark transition-transform duration-200', open !== undefined && (open ? '-rotate-90' : 'rotate-90'))} />
    </button>
  )
}

const topicWord = (topic: string) => {
  const words = topic.replace(/[-_]+/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/** One question at a time, answered with one tap. */
export function Ask({ question, busy, optional, onAnswer }: { question: NonNullable<Question>; busy: boolean; optional: boolean; onAnswer: (value: string) => void }) {
  const choices = question.choices.filter(({ value }, index, all) => all.findIndex((other) => other.value === value) === index)
  return (
    <section aria-label="A question from your agent" aria-busy={busy} className={cx('rounded-lg bg-sea-100 px-5 py-5', busy && 'opacity-70')}>
      <h2 className="font-bold">{question.text}</h2>
      {optional && <p className="mt-1 text-[0.9375rem] text-sea-900">Optional</p>}
      <div className="mt-3 flex flex-wrap gap-2.5">
        {choices.map(({ label, value }) => <Button key={value} variant="secondary" disabled={busy} onClick={() => onAnswer(value)}>{label}</Button>)}
      </div>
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
