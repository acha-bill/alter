import type { Metadata } from 'next'
import { DiscoveriesScreen } from '@/features/discoveries/discoveries-screen'

export const metadata: Metadata = { title: 'Discoveries' }

export default function Page() {
  return <DiscoveriesScreen />
}
