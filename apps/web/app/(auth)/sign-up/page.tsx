import type { Metadata } from 'next'
import { SignUp } from '@/features/auth/sign-up'

export const metadata: Metadata = { title: 'Create your account' }

export default function Page() {
  return <SignUp />
}
