import type { Metadata } from 'next'
import { RemindersScreen } from '@/features/notifications/reminders-screen'

export const metadata: Metadata = { title: 'Reminders' }

export default function Page() {
  return <RemindersScreen />
}
