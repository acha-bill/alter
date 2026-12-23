import type { Metadata } from 'next'
import { BillingScreen } from '@/features/billing/billing-screen'

export const metadata: Metadata = { title: 'Plan and usage' }

export default function Page() {
  return <BillingScreen />
}
