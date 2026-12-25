'use client'

import { useQueryClient } from '@tanstack/react-query'
import { redirect, useRouter } from 'next/navigation'
import { ErrorState, Loading } from '@/components'
import { useDraft } from '@/features/agent/draft'
import { GoalSetup } from '@/features/onboarding/criteria'
import { editable } from '@/features/onboarding/goal'
import type { Draft } from '@/features/onboarding/intention'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { useCatalog, useIntention } from './api'
import { PageError, PageLoading, Subpage } from './parts'

/** Talk can create a draft before the member chooses compatibility checks. */
export function DraftSetup({ id }: { id: string }) {
  const intention = useIntention(id)
  if (!intention.data) return (
    <Subpage back="/intentions" backLabel="All goals">
      {intention.isPending ? <PageLoading label="Loading your draft" /> :
        <PageError error={intention.error} onRetry={() => void intention.refetch()}
          missing={{ title: 'We could not find that draft', link: 'See all your goals', href: '/intentions' }} />}
    </Subpage>
  )
  const saved = intention.data
  if (saved.status !== 'draft') redirect(`/intentions/${saved.id}`)
  return <NewIntentionScreen initial={{ id: saved.id, part: 'review', text: saved.objective, draft: editable(saved) }} />
}

export function NewIntentionScreen({ category, initial }: { category?: string; initial?: Draft }) {
  const me = useMe()
  const catalog = useCatalog()
  const router = useRouter()
  const queries = useQueryClient()
  const selected = catalog.data?.categories.find(item => item.id === category)
  const draftKey = `${me.data?.id}.new-intent.${initial?.id ?? selected?.id ?? 'all'}`
  const [goal, setGoal] = useDraft<Draft>(draftKey)

  if (me.isError) return <ErrorState error={me.error} onRetry={() => void me.refetch()} />
  if (category && catalog.isError) return <ErrorState error={catalog.error} onRetry={() => void catalog.refetch()} />
  if (!me.data || (category && !catalog.data)) return <Loading label="Loading your goal" />

  return (
    <GoalSetup key={draftKey} mode={initial ? 'questions' : 'new'} free={me.data.plan === 'free'} category={selected}
      state={goal ?? initial ?? { part: 'describe', text: '' }} update={setGoal} revisionKey={`${draftKey}.edit`}
      onBack={() => {
        setGoal(null)
        router.replace(initial?.id ? `/intentions/${initial.id}` : '/intentions')
      }}
      onSaved={saved => {
        setGoal(null)
        void queries.invalidateQueries({ queryKey: keys.intentions })
        router.replace(`/intentions/${saved.id}`)
      }} />
  )
}
