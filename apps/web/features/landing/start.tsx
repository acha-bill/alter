'use client'

import { useQuery } from '@tanstack/react-query'
import Link from 'next/link'
import { ButtonLink, Icon } from '@/components'
import { keys } from '@/lib/api/keys'
import { useSession } from '@/lib/auth/session'
import { loadConfig } from '@/lib/config'

/** The one action on this page. Members who are signed in go straight in. */
export function Start() {
  const { status } = useSession()
  const member = status === 'signed_in'
  return (
    <span className="inline-flex max-w-full text-center [&>span]:items-center">
      <ButtonLink href={member ? '/world' : '/sign-up'} size="lg" next={member ? 'You’re signed in on this device.' : 'Free to join · No card needed'}>
        <span className="inline-flex items-center gap-3">{member ? 'Open your World' : 'Create your account'} <Icon name="forward" className="shrink-0" size={21} /></span>
      </ButtonLink>
    </span>
  )
}

export function HeaderLink() {
  const { status } = useSession()
  const to = status === 'signed_in' ? { href: '/world', text: 'Your World' } : { href: '/sign-in', text: 'Sign in' }
  return (
    <Link href={to.href} className="inline-flex min-h-12 items-center rounded-full bg-paper/90 px-5 font-bold text-ink shadow-clay transition-colors hover:bg-white">
      {to.text}
    </Link>
  )
}

export function TestNotice() {
  const { data } = useQuery({ queryKey: keys.config, queryFn: loadConfig, staleTime: Infinity })
  if (!data?.test_members) return null
  return (
    <div>
      <dt className="display text-[1.5rem]">Is this version live?</dt>
      <dd className="mt-2 text-bark">This is a test environment. You’ll see a “Test member” label on accounts created for testing.</dd>
    </div>
  )
}
