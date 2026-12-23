import type { Metadata } from 'next'
import { IntentionsScreen } from '@/features/intentions/intentions-screen'

export const metadata: Metadata = { title: 'Intentions' }

export default function Page() {
  return <IntentionsScreen />
}
