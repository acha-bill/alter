import type { Metadata } from 'next'
import { IntentionsScreen } from '@/features/intentions/intentions-screen'

export const metadata: Metadata = { title: 'Goals' }

export default function Page() {
  return <IntentionsScreen />
}
