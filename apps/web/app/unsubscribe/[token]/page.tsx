import type { Metadata } from 'next'
import { UnsubscribeScreen } from '@/features/notifications/unsubscribe-screen'

export const metadata: Metadata = { title: 'Stop emails' }

export default async function Page({ params }: PageProps<'/unsubscribe/[token]'>) {
  return <UnsubscribeScreen token={(await params).token} />
}
