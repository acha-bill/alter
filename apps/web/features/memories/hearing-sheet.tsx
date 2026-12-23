'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Button, ChoiceGroup, cx, ErrorState, Loading, Sheet, Skeleton } from '@/components'
import { useCatalog } from '@/features/agent/data'
import { SaveProblem } from '@/features/agent/look-panels'
import { api, call, type Schemas } from '@/lib/api/client'
import { errorMessage } from '@/lib/api/errors'
import { keys } from '@/lib/api/keys'
import { kindOf, levelOf, LEVELS, RESTRICTED, type MemoryCategory, type Visibility } from './copy'

type Overrides = Schemas['Disclosure']['overrides']

/** The list with one exception set, replaced or, with null, removed. */
export function withException(overrides: Overrides, intention_category: string, memory_category: MemoryCategory, visibility: Visibility | null): Overrides {
  const rest = overrides.filter((item) => item.intention_category !== intention_category || item.memory_category !== memory_category)
  return visibility ? [...rest, { intention_category, memory_category, visibility }] : rest
}

/** Exactly what another agent could learn, for one kind of search at a time. */
export function HearingSheet({ kinds, agentName, onClose }: { kinds: MemoryCategory[]; agentName: string; onClose: () => void }) {
  const { data: catalog } = useCatalog()
  const [category, setCategory] = useState<string | null>(null)
  const preview = useQuery({
    queryKey: [...keys.disclosure, 'preview', category],
    enabled: category !== null,
    queryFn: ({ signal }) => call(api.GET('/v1/disclosure/preview', { params: { query: { category: category! } }, signal })),
  })
  const label = catalog?.categories.find(({ id }) => id === category)?.label
  const lists = preview.data && [
    { title: 'They can hear', none: 'Nothing.', items: preview.data.shared, look: 'bg-clay-100' },
    { title: 'You are asked first', none: 'Nothing.', items: preview.data.asked_first, look: 'bg-ochre-100' },
    { title: 'Used quietly to choose people, never said', none: 'Nothing.', items: preview.data.used_for_matching, look: 'bg-moss-100' },
    { title: 'Kept out completely', none: 'Nothing.', items: preview.data.never, look: 'bg-oat' },
  ]
  return (
    <Sheet open onClose={onClose} title="What other agents can hear">
      <div className="space-y-7">
        <ChoiceGroup legend={`When ${agentName} is looking for`} hint="Tap a kind of search to see what applies to it." layout="wrap" value={category} onChange={setCategory} options={(catalog?.categories ?? []).map(({ id, label }) => ({ value: id, label }))} />
        {category && (preview.isError ? <ErrorState error={preview.error} onRetry={() => void preview.refetch()} /> : !lists ? (
          <Loading label="Checking what can be heard" className="space-y-3"><Skeleton className="h-20" /><Skeleton className="h-20" /></Loading>
        ) : (
          <>
            <div className="space-y-3" aria-live="polite">
              {lists.map(({ title, none, items, look }) => (
                <section key={title} className={cx('rounded-lg px-5 py-4 leading-snug', look)}>
                  <h3 className="font-bold">{title}</h3>
                  {items.length ? <ul className="mt-1.5 space-y-1">{items.map((item) => <li key={item}>“{item}”</li>)}</ul> : <p className="mt-1">{none}</p>}
                </section>
              ))}
              <p className="text-[0.9375rem] leading-snug text-bark">Addresses and contact details are never said, whatever a memory is set to.</p>
            </div>
            <Exceptions key={category} category={category} label={label ?? 'this'} kinds={kinds} />
          </>
        ))}
      </div>
    </Sheet>
  )
}

function Exceptions({ category, label, kinds }: { category: string; label: string; kinds: MemoryCategory[] }) {
  const client = useQueryClient()
  const [open, setOpen] = useState<MemoryCategory | null>(null)
  /** Shows the tap at once, until what is saved has been read again. */
  const [tapped, setTapped] = useState<Visibility | 'none' | null>(null)
  const rules = useQuery({ queryKey: [...keys.disclosure, 'exceptions'], queryFn: ({ signal }) => call(api.GET('/v1/disclosure', { signal })) })
  const save = useMutation({
    mutationFn: async ({ kind, level }: { kind: MemoryCategory; level: Visibility | null }) => {
      // The whole list is replaced, so start from what is saved now.
      const { overrides } = await call(api.GET('/v1/disclosure'))
      return call(api.PUT('/v1/disclosure', { body: { overrides: withException(overrides, category, kind, level) } }))
    },
    onSettled: () => client.invalidateQueries({ queryKey: keys.disclosure }),
  })
  if (!rules.data) return rules.isError ? <ErrorState error={rules.error} onRetry={() => void rules.refetch()} /> : <Skeleton className="h-24" />
  if (!kinds.length) return null
  return (
    <section>
      <h3 className="display text-[1.375rem]">Exceptions for “{label}”</h3>
      <p className="mt-1 mb-3 leading-snug text-bark">An exception applies only to this kind of search and replaces what each memory says. It saves as soon as you tap.</p>
      {save.error && <SaveProblem className="mb-3" message={errorMessage(save.error)} />}
      <ul className="divide-y divide-dashed divide-ink/20">
        {kinds.map((kind) => {
          const rule = rules.data.overrides.find((item) => item.intention_category === category && item.memory_category === kind)?.visibility
          return (
            <li key={kind} className="py-3">
              <div className="flex items-center justify-between gap-3">
                <p className="min-w-0 leading-snug"><strong>{kindOf(kind).label}</strong><br /><span className="text-bark">{rule ? `Exception: ${levelOf(rule).label}` : 'As set on each memory'}</span></p>
                <Button variant="secondary" aria-expanded={open === kind} onClick={() => setOpen(open === kind ? null : kind)}>{open === kind ? 'Close' : 'Change'}<span className="sr-only"> {kindOf(kind).label}</span></Button>
              </div>
              {open === kind && (
                <ChoiceGroup
                  className="mt-3" hideLegend legend={`${kindOf(kind).label}, when looking for ${label}`} value={tapped ?? rule ?? 'none'}
                  onChange={(value) => {
                    if (tapped) return
                    setTapped(value)
                    save.mutate({ kind, level: value === 'none' ? null : value }, { onSettled: () => setTapped(null) })
                  }}
                  options={[{ value: 'none' as const, label: 'As set on each memory', description: 'No exception.' }, ...[...LEVELS, RESTRICTED].map(({ value, label, means }) => ({ value, label, description: means }))]}
                />
              )}
            </li>
          )
        })}
      </ul>
    </section>
  )
}
