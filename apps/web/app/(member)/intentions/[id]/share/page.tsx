import type { Metadata } from 'next'
import { ShareScreen } from '@/features/links/share-screen'

export const metadata: Metadata = { title: 'Share this goal' }

export default async function Page({ params }: PageProps<'/intentions/[id]/share'>) {
  return <ShareScreen id={(await params).id} />
}
