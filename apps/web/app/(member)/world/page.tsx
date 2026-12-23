import type { Metadata } from 'next'
import { WorldScreen } from '@/features/world/world-screen'

export const metadata: Metadata = { title: 'World' }

export default function Page() {
  return <WorldScreen />
}
