import type { Metadata } from 'next'
import { NewGroupScreen } from '@/features/groups/new-group-screen'

export const metadata: Metadata = { title: 'Start a group' }

export default function Page() {
  return <NewGroupScreen />
}
