import type { Metadata } from 'next'
import { AccountDeletedScreen } from '@/features/settings/account-deleted-screen'

export const metadata: Metadata = { title: 'Account deleted', robots: { index: false } }

export default function Page() {
  return <AccountDeletedScreen />
}
