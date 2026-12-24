import type { Metadata } from 'next'
import { DraftSetup, NewIntentionScreen } from '@/features/intentions/new-intention'

export const metadata: Metadata = { title: 'New intention' }

/** `?category=sports` starts with that category chosen. */
export default async function Page({ searchParams }: PageProps<'/intentions/new'>) {
  const { category, draft } = await searchParams
  if (typeof draft === 'string' && draft) return <DraftSetup id={draft} />
  return <NewIntentionScreen category={typeof category === 'string' ? category : undefined} />
}
