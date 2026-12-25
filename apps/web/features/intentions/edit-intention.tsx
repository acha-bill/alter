'use client'

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { useState, type FormEvent, type ReactNode } from 'react'
import { Button, ButtonLink, ChoiceGroup, ErrorState, Icon, IconButton, Loading, Segmented, Skeleton, TextField, useToast } from '@/components'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { placeOf } from '@/lib/place'
import { useDiscoveryControls, useIntention, useMyAgent, type Intention, type MyAgent, type Slot } from './api'
import { approachFor, cleanApproach, needsReview } from './approach'
import { ApproachEditor } from './approach-editor'
import { PageError, PageLoading, Problem, Subpage } from './parts'
import { ANYWHERE, autonomyWords, conditionsOf, isOver, moment, slots, termsFrom, topicName, type Condition, type Weight } from './words'

export function EditIntentionScreen({ id }: { id: string }) {
  const intention = useIntention(id)
  const agent = useMyAgent()
  return (
    <Subpage back={`/intentions/${id}`} backLabel="Go back without saving" title="Change who I look for">
      {intention.isPending ? (
        <PageLoading label="Loading this goal" />
      ) : !intention.data ? (
        <PageError error={intention.error} onRetry={() => void intention.refetch()} missing={{ title: 'We could not find that goal', link: 'See all your goals', href: '/intentions' }} />
      ) : isOver(intention.data) ? (
        <div className="space-y-5">
          <p>This goal has ended, so it cannot be changed. You can start a new one.</p>
          <ButtonLink href={`/intentions/new?category=${intention.data.category}`}>Start a new goal</ButtonLink>
        </div>
      ) : (
        // Later refetches must not overwrite what is being typed, so the form keeps its first copy.
        <Form key={id} intention={intention.data} agent={agent} />
      )}
    </Subpage>
  )
}

const distances = [5, 10, 25, 50, 100, 500, ANYWHERE]
const sizes = [3, 4, 5, 6, 8, 10, 12]
type Ends = 'never' | 'month' | 'quarter' | 'kept'

function monthsFromNow(months: number) {
  const date = new Date()
  date.setMonth(date.getMonth() + months)
  return date.toISOString()
}

/** Every part of the form is one question with its own heading, separated like stitched panels. */
function Part({ children }: { children: ReactNode }) {
  return <div className="space-y-5 border-t-2 border-dashed border-ink/15 pt-7">{children}</div>
}

/** Stands in for the distance choice when there is no city to measure from. */
function Where({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <p className="font-bold">{title}</p>
      <p className="mt-1 text-[0.9375rem] text-bark">{children} You can change your place in Settings, under My location.</p>
    </div>
  )
}

function Form({ intention, agent }: { intention: Intention; agent: MyAgent }) {
  const router = useRouter()
  const toast = useToast()
  const queries = useQueryClient()
  const [approach, setApproach] = useState(() => approachFor(intention))
  const [objective, setObjective] = useState(intention.objective)
  const [topics, setTopics] = useState(intention.topics ?? [])
  const [conditions, setConditions] = useState(() => conditionsOf(intention))
  const [level, setLevel] = useState(intention.level ?? 'any')
  const [availability, setAvailability] = useState<Slot[]>(intention.availability ?? [])
  const [distance, setDistance] = useState(intention.max_distance_km ?? 25)
  const [remote, setRemote] = useState(intention.remote_ok ?? false)
  const [size, setSize] = useState(intention.mode === 'group' ? (intention.group_size ?? 4) : 1)
  const [recurrence, setRecurrence] = useState(intention.recurrence ?? 'one_time')
  const [autonomy, setAutonomy] = useState<Schemas['Autonomy'] | 'agent'>(intention.autonomy ?? 'agent')
  const [ends, setEnds] = useState<Ends>(intention.expires_at ? 'kept' : 'never')
  const draft = intention.status === 'draft'
  const { data: me } = useMe()
  const place = me && placeOf(me)

  const save = useMutation({
    mutationFn: () =>
      call(
        api.PATCH('/v1/intentions/{id}', {
          params: { path: { id: intention.id } },
          body: {
            objective: objective.trim(),
            ...cleanApproach(approach),
            topics,
            level,
            availability,
            max_distance_km: distance,
            remote_ok: remote,
            mode: size === 1 ? 'one_to_one' : 'group',
            group_size: size === 1 ? null : size,
            recurrence,
            autonomy: autonomy === 'agent' ? null : autonomy,
            expires_at: ends === 'never' ? null : ends === 'kept' ? intention.expires_at : monthsFromNow(ends === 'month' ? 1 : 3),
            ...termsFrom(conditions),
          },
        }),
      ),
    onSuccess: (saved) => {
      queries.setQueryData([...keys.intentions, intention.id], saved)
      void queries.invalidateQueries({ queryKey: keys.intentions })
      toast({ message: draft ? 'Saved. Nothing has been sent out yet.' : intention.status === 'active' ? 'Saved. I am looking again with these details.' : 'Saved. I use this when you resume.' })
      router.push(`/intentions/${intention.id}`)
    },
  })
  const empty = !objective.trim()
  const invalid = needsReview(approach)

  function submit(event: FormEvent) {
    event.preventDefault()
    if (!empty && !invalid && !save.isPending) save.mutate()
  }

  return (
    <div className="space-y-8">
      <form onSubmit={submit} noValidate className="space-y-8">
        <TextField label="What you want" hint={intention.shared ? 'One sentence. Anyone with this goal’s link can read it.' : 'One sentence. Only you and your agent see it.'} maxLength={200} value={objective} onChange={(event) => setObjective(event.target.value)} error={empty && 'Say in a few words what you want.'} />

        <ApproachEditor value={{ ...intention, objective, ...approach }} onChange={setApproach} disabled={save.isPending} />

        {topics.length > 0 && (
          <Part>
            <div>
              <p className="font-bold">Topics I search for</p>
              <p className="mt-1 text-[0.9375rem] text-bark">I took these from your words. Remove one and I stop using it.</p>
              <ul className="mt-3 flex flex-wrap gap-2.5">
                {topics.map((topic) => (
                  <li key={topic} className="flex items-center rounded-full bg-paper pl-4 shadow-clay ring-1 ring-ink/12">
                    {topicName(topic)}
                    <button type="button" onClick={() => setTopics(topics.filter((item) => item !== topic))} className="grid size-11 place-items-center rounded-full hover:bg-ink/7">
                      <Icon name="close" size={17} />
                      <span className="sr-only">Remove {topicName(topic)}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          </Part>
        )}

        <Part><Conditions value={conditions} onChange={setConditions} /></Part>

        <Part>
          <ChoiceGroup layout="wrap" legend="Level of the other person" hint="For things where it matters, such as a sport or a language." value={level} onChange={setLevel} options={[
            { value: 'any', label: 'Any level' }, { value: 'beginner', label: 'Beginner' }, { value: 'intermediate', label: 'Intermediate' }, { value: 'advanced', label: 'Advanced' },
          ]} />
        </Part>

        <Part>
          <ChoiceGroup multiple layout="wrap" legend="When you are free" hint={availability.length ? 'I look for people who are free at one of these times or more.' : 'Nothing is chosen, so any time is fine.'} value={availability} onChange={setAvailability} options={slots} />
        </Part>

        <Part>
          {place === null ? <Where title="Where they can be">You haven’t chosen a place, so I can only look online.</Where>
          : place?.wide ? <Where title={`Anywhere in ${place.name}`}>You chose {place.label}, so I look across all of it. Distance is only used with a city.</Where>
          : <ChoiceGroup
            layout="wrap"
            legend="How far away they can be"
            hint={`Measured from the centre of ${place?.name ?? 'your city'}. Nobody sees the distance exactly. Someone who looks across a whole province or country that includes it can match too.`}
            value={String(distance)}
            onChange={(value) => setDistance(Number(value))}
            options={[...new Set([...distances, distance])].sort((a, b) => a - b).map((km) => ({ value: String(km), label: km >= ANYWHERE ? 'Any distance' : `Within ${km} km` }))}
          />}
          <ChoiceGroup legend="Meeting online" value={remote ? 'yes' : 'no'} onChange={(value) => setRemote(value === 'yes')} options={[
            { value: 'no', label: 'In person only', description: place === null ? 'I can’t look for anyone until you choose a place.' : place?.wide ? `I only look in ${place.name}.` : 'I only look within the distance above.' },
            { value: 'yes', label: 'Online is fine too', description: 'I also bring people who live farther away but would meet online.' },
          ]} />
        </Part>

        <Part>
          <ChoiceGroup layout="wrap" legend="How many people" hint="A group counts you. Each person is asked separately before anyone joins." value={String(size)} onChange={(value) => setSize(Number(value))} options={[
            { value: '1', label: 'One person' },
            ...[...new Set(size === 1 ? sizes : [...sizes, size])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: `Group of ${n}` })),
          ]} />
          <ChoiceGroup legend="Once or regularly" value={recurrence} onChange={setRecurrence} options={[
            { value: 'one_time', label: 'Once', description: 'For one occasion, or to find one person.' },
            { value: 'recurring', label: 'Regularly', description: 'I look for people who want to do this again and again.' },
          ]} />
        </Part>

        <Part>
          <ChoiceGroup legend="How picky I should be" value={autonomy} onChange={setAutonomy} options={[
            { value: 'agent', label: 'Same as my general setting', description: agent.autonomy ? `That is ${autonomyWords[agent.autonomy].label.toLowerCase()} now. If you change it on the Agent page, this changes too.` : 'What you chose on the Agent page.' },
            ...(['selective', 'balanced', 'exploratory'] as const).map((value) => ({ value, label: autonomyWords[value].label, description: autonomyWords[value].effect })),
          ]} />
        </Part>

        <Part>
          <ChoiceGroup legend="How long I should look" value={ends} onChange={setEnds} options={[
            { value: 'never', label: 'Until I stop you' },
            ...(intention.expires_at ? [{ value: 'kept' as const, label: `As it is now: I stop ${moment(intention.expires_at, new Date())}` }] : []),
            { value: 'month', label: 'One month from today' },
            { value: 'quarter', label: 'Three months from today' },
          ]} />
        </Part>

        <div className="space-y-5 rounded-xl bg-moss-100 p-5 sm:p-7">
          {invalid && <Problem>Check your match questions before saving.</Problem>}
          {save.isError && <Problem>{errorMessage(save.error)}</Problem>}
          <Button type="submit" size="lg" block busy={save.isPending} busyLabel="Saving" disabled={empty || invalid} next={draft ? 'You go back to the summary. Nobody is contacted yet.' : intention.status === 'active' ? 'I look again straight away with these details. People I already brought you stay.' : 'I use these details when you resume. People I already brought you stay.'}>Save changes</Button>
          <ButtonLink block variant="quiet" href={`/intentions/${intention.id}`}>Go back without saving</ButtonLink>
        </div>
      </form>
      <Unasked agent={agent} />
    </div>
  )
}

const weights: { value: Weight; label: string }[] = [{ value: 'must', label: 'Must' }, { value: 'prefer', label: 'Prefer' }, { value: 'avoid', label: 'Avoid' }]
const effects: Record<Weight, string> = {
  must: 'I leave out anyone who does not meet this. If I cannot tell, I ask.',
  prefer: 'A better fit with it, still possible without it.',
  avoid: 'I never bring anyone this applies to.',
}
const MOST = 10

function Conditions({ value, onChange }: { value: Condition[]; onChange: (value: Condition[]) => void }) {
  const [text, setText] = useState('')
  const label = text.trim()
  const known = value.some((item) => item.label.toLowerCase() === label.toLowerCase())
  const full = value.filter(({ weight }) => weight === 'prefer').length >= MOST

  function add() {
    if (!label || known || full) return
    onChange([...value, { label, topic: null, weight: 'prefer' }])
    setText('')
  }

  return (
    <fieldset className="min-w-0">
      <legend className="font-bold">What matters about the person</legend>
      <p className="mt-1 text-[0.9375rem] text-bark">Add one thing at a time, then tap how much it matters.</p>
      <ul className="mt-4 space-y-3">
        {value.map((item, index) => (
          <li key={item.label} className="animate-pop rounded-lg bg-paper p-3 pl-4.5 shadow-clay ring-1 ring-ink/10">
            <div className="flex items-start justify-between gap-2">
              <p className="min-w-0 pt-2 font-bold">{item.label}</p>
              <IconButton icon="close" label={`Remove “${item.label}”`} className="bg-transparent shadow-none ring-0" onClick={() => onChange(value.filter((_, at) => at !== index))} />
            </div>
            <Segmented className="mt-1.5 max-w-sm" label={`How much “${item.label}” matters`} options={weights} value={item.weight} onChange={(weight) => onChange(value.map((other, at) => (at === index ? { ...other, weight } : other)))} />
            <p className="mt-2 text-[0.9375rem] text-bark">{effects[item.weight]}</p>
          </li>
        ))}
      </ul>
      <div className="mt-4 flex flex-col gap-3 sm:flex-row sm:items-end">
        <TextField
          className="flex-1"
          label="Something else that matters"
          hint="For example: plays for fun, speaks French, does not smoke."
          optional
          maxLength={120}
          value={text}
          error={known ? 'That is already on your list.' : full ? `That is the most I can weigh. Remove one first.` : undefined}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            // Enter adds the condition. It must not save the whole form.
            if (event.key !== 'Enter') return
            event.preventDefault()
            add()
          }}
        />
        <Button variant="secondary" icon="plus" className="sm:h-14" disabled={!label || known || full} onClick={add}>Add to the list</Button>
      </div>
    </fieldset>
  )
}

type Controls = Schemas['DiscoveryControls']
type Pace = 'off' | Controls['frequency']

/** Applies to the whole account, so it is saved on its own and says so. */
function Unasked({ agent }: { agent: MyAgent }) {
  const { controls, save, current } = useDiscoveryControls()
  const pace: Pace | null = current ? (current.serendipity_enabled ? current.frequency : 'off') : null
  return (
    <section aria-labelledby="unasked" className="border-t-2 border-dashed border-ink/15 pt-7">
      <h2 id="unasked" className="display text-[1.625rem]">Unexpected suggestions</h2>
      <p className="mt-2 mb-4 text-bark">I keep looking for people who fit your active goals. This setting only limits how often I suggest someone outside them. Your choice saves immediately and applies across the island.</p>
      {controls.isPending ? (
        <Loading label="Loading how often I report"><Skeleton className="h-28 rounded-lg" /></Loading>
      ) : !controls.data ? (
        <ErrorState className="py-4" error={controls.error} onRetry={() => void controls.refetch()} />
      ) : (
        <>
          <ChoiceGroup<Pace> legend="Suggestions you did not ask for" value={pace} onChange={(value) => !save.isPending && save.mutate(value === 'off' ? { serendipity_enabled: false } : { serendipity_enabled: true, frequency: value })} options={[
            { value: 'daily', label: 'At most once a day' },
            { value: 'weekly', label: 'At most once a week' },
            { value: 'monthly', label: 'At most once a month' },
            { value: 'off', label: 'Never', description: 'I only look for people you asked for. Chance conversations on walks stop too.' },
          ]} />
          <p role="status" className="mt-3 text-[0.9375rem] text-bark">{save.isPending ? 'Saving.' : save.isSuccess ? 'Saved for all your goals.' : ''}</p>
          {save.isError && <Problem>{errorMessage(save.error)}</Problem>}
          {agent.autonomy === 'selective' && pace !== 'off' && <p className="mt-2 text-[0.9375rem] text-bark">Your general setting is selective, so I do not make these suggestions at the moment.</p>}
        </>
      )}
    </section>
  )
}
