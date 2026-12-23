import type { Metadata } from 'next'
import { IntentionScreen } from '@/features/intentions/intention-screen'

export const metadata: Metadata = { title: 'Intention' }

export default async function Page({ params }: PageProps<'/intentions/[id]'>) {
  return <IntentionScreen id={(await params).id} />
}
