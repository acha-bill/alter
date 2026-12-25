import type { Metadata } from 'next'
import { SignUp } from '@/features/auth/sign-up'

export const metadata: Metadata = { title: 'Create your account' }

export default async function Page({ searchParams }: PageProps<'/sign-up'>) {
  const { next } = await searchParams
  return <SignUp googleOnly={process.env.GOOGLE_ONLY === 'true'} next={typeof next === 'string' ? next : undefined} />
}
