import type { Metadata } from 'next'
import { DiscoveryScreen } from '@/features/discoveries/discovery-screen'

export const metadata: Metadata = { title: 'Discovery' }

export default async function Page({ params }: PageProps<'/discoveries/[id]'>) {
  return <DiscoveryScreen id={(await params).id} />
}
