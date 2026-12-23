import type { Metadata } from 'next'
import { NewIntentionScreen } from '@/features/intentions/new-intention'

export const metadata: Metadata = { title: 'New intention' }

/** `?category=sports` starts with that category chosen. */
export default async function Page({ searchParams }: PageProps<'/intentions/new'>) {
  const { category } = await searchParams
  return <NewIntentionScreen category={typeof category === 'string' ? category : undefined} />
}
