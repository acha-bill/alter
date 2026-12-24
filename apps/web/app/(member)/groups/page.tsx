import type { Metadata } from 'next'
import { Page } from '@/components'
import { GroupList } from '@/features/groups/group-list'

export const metadata: Metadata = { title: 'Groups' }

export default function GroupsPage() {
  return <Page title="Groups"><GroupList /></Page>
}
