import type { Metadata } from 'next'
import { InviteScreen } from '@/features/links/invite-screen'

export const metadata: Metadata = { title: 'Send your agent' }

export default function Page() {
  return <InviteScreen />
}
