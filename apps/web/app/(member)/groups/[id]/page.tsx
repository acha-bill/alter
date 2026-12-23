import type { Metadata } from 'next'
import { GroupScreen } from '@/features/groups/group-screen'

export const metadata: Metadata = { title: 'Group' }

export default async function Page({ params }: PageProps<'/groups/[id]'>) {
  return <GroupScreen id={(await params).id} />
}
