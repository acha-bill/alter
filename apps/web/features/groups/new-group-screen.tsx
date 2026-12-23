'use client'

import Link from 'next/link'
import { useRouter } from 'next/navigation'
import { useRef, useState } from 'react'
import { Banner, Button, ButtonLink, ChoiceGroup, EmptyState, ErrorState, Icon, Loading, Page, Skeleton, TextArea, TextField } from '@/components'
import { useCategories, useConnections } from '@/features/connections/use-connections'
import { errorMessage } from '@/lib/api/errors'
import { cadences, LARGEST, SMALLEST, TO_START, type Cadence } from './group'
import { PickPeople } from './pick-people'
import { useCreateGroup } from './use-groups'

export function NewGroupScreen() {
  const connections = useConnections()
  const back = (
    <Link href="/chats?view=groups" className="safe-top -ml-1 inline-flex min-h-11 items-center gap-1.5 font-bold"><Icon name="back" size={20} />Your groups</Link>
  )
  return (
    <>
      <div className="mx-auto w-full max-w-3xl px-5 sm:px-8">{back}</div>
      <Page title="Start a group" intro={`A shared chat for ${SMALLEST} to ${LARGEST} people. It opens once ${TO_START} people have joined, counting you.`}>
        {connections.data ? (
          connections.data.items.length ? <Form connections={connections.data.items} /> : (
            <EmptyState title="You need people to invite first" action={<ButtonLink href="/discoveries" variant="secondary">See who your agent has found</ButtonLink>}>
              Only people you are connected to can be invited to a group. You have no connections yet.
            </EmptyState>
          )
        ) : connections.isError ? <ErrorState error={connections.error} onRetry={() => void connections.refetch()} /> : (
          <Loading label="Loading the people you can invite" className="space-y-4"><Skeleton className="h-20" /><Skeleton className="h-32" /><Skeleton className="h-20" /></Loading>
        )}
      </Page>
    </>
  )
}

function Form({ connections }: { connections: NonNullable<ReturnType<typeof useConnections>['data']>['items'] }) {
  const router = useRouter()
  const create = useCreateGroup()
  const catalog = useCategories()
  const form = useRef<HTMLDivElement>(null)
  const [name, setName] = useState('')
  const [purpose, setPurpose] = useState('')
  const [category, setCategory] = useState<string | null>(null)
  const [cadence, setCadence] = useState<Cadence | null>(null)
  const [size, setSize] = useState(6)
  const [invited, setInvited] = useState<string[]>([])
  const [checked, setChecked] = useState(false)

  const problems = {
    name: name.trim() ? undefined : 'Give the group a name.',
    purpose: purpose.trim() ? undefined : 'Say what the group is for, so people know what they are joining.',
    category: category ? undefined : 'Choose the closest one.',
    cadence: cadence ? undefined : 'Choose how often you would meet.',
    invited: invited.length ? undefined : 'Choose at least one person. A group of one cannot start.',
  }
  const show: Partial<typeof problems> = checked ? problems : {}

  function submit() {
    setChecked(true)
    const first = (Object.keys(problems) as (keyof typeof problems)[]).find((key) => problems[key])
    if (first) {
      const part = form.current?.querySelector(`[data-part="${first}"]`)
      part?.scrollIntoView({ block: 'start' })
      part?.querySelector<HTMLElement>('input, textarea')?.focus({ preventScroll: true })
      return
    }
    create.mutate(
      { name: name.trim(), purpose: purpose.trim(), category: category!, cadence: cadence!, target_size: size, invite_connection_ids: invited },
      { onSuccess: (group) => router.replace(`/groups/${group.id}`) },
    )
  }

  return (
    <div ref={form} className="space-y-9 [&>[data-part]]:scroll-mt-24">
      <div data-part="name"><TextField label="Name" hint="Everyone you invite sees it." placeholder="Sunday runners" maxLength={60} value={name} onChange={(event) => setName(event.target.value)} error={show.name} /></div>
      <div data-part="purpose"><TextArea label="What is it for?" hint="One or two sentences. Leave out home addresses and phone numbers." maxLength={300} rows={3} value={purpose} onChange={(event) => setPurpose(event.target.value)} error={show.purpose} /></div>
      <div data-part="category">
        {catalog.data ? (
          <ChoiceGroup layout="wrap" legend="What kind of group is it?" value={category} onChange={setCategory} error={show.category} options={catalog.categories.filter(({ sensitive }) => !sensitive).map(({ id, label }) => ({ value: id, label }))} />
        ) : catalog.isError ? <ErrorState title="The kinds of group did not load" error={catalog.error} onRetry={() => void catalog.refetch()} /> : <Loading label="Loading the kinds of group"><Skeleton className="h-28" /></Loading>}
      </div>
      <div data-part="cadence"><ChoiceGroup layout="wrap" legend="How often would you meet?" hint="This tells people what to expect. It does not put anything in a calendar." value={cadence} onChange={setCadence} error={show.cadence} options={cadences} /></div>
      <fieldset className="min-w-0">
        <legend className="font-bold">How many people at most?</legend>
        <p className="mt-1 mb-3 text-[0.9375rem] leading-snug text-bark">Counting you.</p>
        <div className="flex items-center gap-[min(1rem,3vw)]">
          <Step label="One fewer" disabled={size <= Math.max(SMALLEST, invited.length + 1)} onClick={() => setSize(size - 1)}>−</Step>
          <output aria-live="polite" className="display min-w-0 max-w-32 flex-1 text-center text-[1.75rem]">{size} people</output>
          <Step label="One more" disabled={size >= LARGEST} onClick={() => setSize(size + 1)}>+</Step>
        </div>
      </fieldset>
      <div data-part="invited">
        <PickPeople connections={connections} value={invited} onChange={setInvited} max={size - 1} legend="Who would you like to invite?" hint={`People you are connected to. Choose up to ${size - 1}. Each one decides alone, and nobody is told who said no.`} error={show.invited} />
      </div>
      <div className="space-y-4">
        {create.isError && <Banner tone="problem">{errorMessage(create.error)}</Banner>}
        <Button size="lg" busy={create.isPending} busyLabel="Starting the group" next={`They get an invitation that lasts 14 days. The chat opens when ${TO_START} people have joined.`} onClick={submit}>
          {invited.length ? `Start the group and invite ${invited.length}` : 'Start the group'}
        </Button>
      </div>
    </div>
  )
}

function Step({ label, children, ...rest }: { label: string; disabled: boolean; onClick: () => void; children: string }) {
  return <button type="button" aria-label={label} {...rest} className="display grid size-[52px] shrink-0 place-items-center rounded-full bg-paper text-[1.75rem] leading-none shadow-clay ring-1 ring-ink/12 hover:bg-white disabled:opacity-40">{children}</button>
}
