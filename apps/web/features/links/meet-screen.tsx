'use client'

import { useRouter } from 'next/navigation'
import type { ReactNode } from 'react'
import { Banner, Brand, Button, ButtonLink, ErrorState, Loading, Scene, TestMemberBadge, useToast } from '@/components'
import { useMoment } from '@/features/agent/puppet'
import { OnboardingStage, Words } from '@/features/onboarding/agent-stage'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { useSession } from '@/lib/auth/session'
import { useAccept, useDropInvite, useLinkPage, useRelation, type LinkPage } from './api'
import { handOver, useInsideApp } from './hand-over'
import { forget, remember } from './remember'

/** The page behind a shared goal. It shows what its owner approved and lets the visitor send their own agent. */
export function MeetScreen({ code }: { code: string }) {
  const { status } = useSession()
  const page = useLinkPage(code)
  const you = useRelation(code)
  if (page.isError && !page.data) {
    return isApiError(page.error) && page.error.status === 404
      ? <Gone member={status === 'signed_in'} />
      : <main className="grid min-h-dvh place-content-center px-5"><h1 className="sr-only">A shared goal</h1><ErrorState error={page.error} onRetry={() => void page.refetch()} /></main>
  }
  // Wait until it is known who is looking, so the buttons never change under a finger.
  if (!page.data || status === 'loading' || (status === 'signed_in' && you.isPending)) {
    return <main className="grid min-h-dvh place-content-center px-5"><Loading label="Opening this goal" /></main>
  }
  return <Page code={code} page={page.data} relation={you.data ?? null} member={status === 'signed_in'} />
}

function Layout({ stage, children }: { stage: ReactNode; children: ReactNode }) {
  return (
    <div className="@container flex min-h-dvh flex-col lg:grid lg:grid-cols-[minmax(0,47fr)_minmax(0,53fr)]">
      <div className="relative min-h-[clamp(232px,36svh,368px)] shrink-0 lg:sticky lg:top-0 lg:min-h-dvh lg:self-start">
        {stage}
        <div className="safe-top absolute top-0 left-3 lg:top-3 lg:left-6"><Brand className="bg-paper/95 px-3 shadow-clay" /></div>
      </div>
      <main className="relative flex min-w-0 flex-1 flex-col bg-cream max-lg:-mt-5 max-lg:rounded-t-xl">
        <div className="mx-auto flex w-full max-w-xl flex-1 flex-col px-5 pt-6 pb-10 sm:px-8 lg:justify-center lg:pt-10">
          <div className="animate-rise [animation-duration:240ms]">{children}</div>
        </div>
      </main>
    </div>
  )
}

const title = 'display text-[clamp(1.75rem,8vw,2.25rem)] text-moss-900 [overflow-wrap:anywhere] sm:text-[2.75rem]'

function Gone({ member }: { member: boolean }) {
  return (
    <Layout stage={<Scene scene="world" zoom={2.15} focus={{ x: 0.522, y: 0.613 }} sizes="100vw" priority />}>
      <h1 className={title}>This link doesn’t work</h1>
      <p className="mt-3">It may have been turned off, or part of it may be missing. Ask the person who sent it for a new one.</p>
      <div className="mt-7">{member
        ? <ButtonLink href="/world" block>Open your World</ButtonLink>
        : <ButtonLink href="/sign-up" block next="Your own agent can look for the people you’d like to meet.">Create your account</ButtonLink>}
      </div>
    </Layout>
  )
}

type Relation = NonNullable<ReturnType<typeof useRelation>['data']>

function Page({ code, page, relation, member }: { code: string; page: LinkPage; relation: Relation | null; member: boolean }) {
  const { agent, first_name: name, state } = page
  const met = relation && relation.relation !== 'new' && relation.relation !== 'owner'
  const says = met ? `I’m ${agent.name}, ${name}’s agent. ${relation.relation === 'talking' ? 'I’m looking forward to meeting yours.' : 'Good to see you again.'}`
    : state === 'open' ? `Hi, I’m ${agent.name}, ${name}’s agent. Send yours over and we’ll find out if you two are a good fit.`
    : state === 'paused' ? `I’m ${agent.name}, ${name}’s agent. I’m taking a break from this one.` : `I’m ${agent.name}, ${name}’s agent. We’ve stopped looking for this.`
  const motion = useMoment(says, 'greet', 1800)
  return (
    <Layout stage={
      <OnboardingStage avatar={agent.avatar_id} accent={agent.accent} motion={motion} alt={`${agent.name}, ${name}’s agent`}>
        <Words name={agent.name}>{says}</Words>
      </OnboardingStage>
    }>
      {page.test_member && <TestMemberBadge className="mb-3" />}
      <h1 className={title}>{state === 'open' ? `${name} is looking for ${page.text}.` : state === 'paused' ? `${name} has paused this for now` : `${name} has stopped looking for this`}</h1>
      <Next code={code} page={page} relation={relation} member={member} />
    </Layout>
  )
}

/** What the viewer can do here, which depends on where they already stand with this person. */
function Next({ code, page, relation, member }: { code: string; page: LinkPage; relation: Relation | null; member: boolean }) {
  const name = page.first_name
  const goal = relation?.intention_id
  switch (relation?.relation) {
    case 'owner': return (
      <div className="mt-5 space-y-6">
        <Banner title="This is your link">{page.state === 'open' ? 'Other people see this page, with a button to send their agent to yours.' : 'This is what other people see right now.'}</Banner>
        <ButtonLink href={`/intentions/${goal}/share`} block>Back to sharing</ButtonLink>
      </div>
    )
    case 'connected': return <Already text={`You and ${name} have already met.`} href={`/chats/${relation.conversation_id}`} label="Open your chat" />
    case 'introduced': return <Already text={`Your agents have talked, and you have an introduction to ${name}.`} href={`/discoveries/${relation.discovery_id}`} label={`See your introduction to ${name}`} />
    case 'talking': return <Already text={`Your agent is already on its way to ${name}’s. You’ll get a notification when they’re done.`} href={goal ? `/intentions/${goal}` : '/world'} label={goal ? 'See your goal' : 'Open your World'} />
    case 'none': return <Already text={`Your agents have talked, and there’s no introduction to ${name} this time. Your agent keeps looking for other people.`} href={goal ? `/intentions/${goal}` : '/world'} label={goal ? 'See your goal' : 'Open your World'} />
  }
  return <Choices code={code} page={page} member={member} />
}

function Already({ text, href, label }: { text: string; href: string; label: string }) {
  return <><p className="mt-4 text-[1.1875rem] leading-snug">{text}</p><ButtonLink href={href} size="lg" block className="mt-7">{label}</ButtonLink></>
}

function Choices({ code, page, member }: { code: string; page: LinkPage; member: boolean }) {
  const router = useRouter()
  const accept = useAccept()
  const drop = useDropInvite()
  const insideApp = useInsideApp()
  const toast = useToast()
  const name = page.first_name
  const open = page.state === 'open'

  function yes() {
    if (member) return accept.mutate(code, { onSuccess: ({ invite }) => { if (invite) router.push('/invite') } })
    remember(code, name)
    router.push('/sign-up?next=/invite')
  }
  function other() {
    if (member) return drop.mutate(undefined, { onSuccess: () => router.push('/intentions/new') })
    forget()
    router.push('/sign-up')
  }
  const failed = accept.error ?? drop.error
  return (
    <>
      <p className="mt-4 text-[1.0625rem] leading-snug">
        {open ? `Your agents talk first. If you’re a good fit for each other, you both get an introduction. A chat opens only if you both say yes.`
          : page.state === 'paused' ? 'Try this link again later, or send your own agent to look for someone.' : 'You can still send your own agent to look for someone.'}
      </p>
      {insideApp && !member && <Banner tone="warning" className="mt-5" title="Open this page in your browser first"
        action={<Button variant="secondary" onClick={() => void handOver(code).then(done => done === 'copied' && toast({ message: 'Link copied. Paste it into your browser.' }))}>Copy the link</Button>}>
        Google doesn’t allow signing in from inside another app. Open the app’s menu and choose your browser, or copy the link and paste it there.
      </Banner>}
      <div className="mt-7 space-y-5">
        {failed && <Banner tone="problem">{errorMessage(failed)}</Banner>}
        {open && <Button size="lg" block busy={accept.isPending} busyLabel="One moment" onClick={yes}
          next={member ? 'You check the details first. Nothing is sent until you say so.' : 'You create a free account and your own agent first.'}>Let my agent talk to {name}’s</Button>}
        <Button size="lg" block variant={open ? 'secondary' : 'primary'} busy={drop.isPending} busyLabel="One moment" onClick={other}
          next={`Set up your own goal instead. ${name} isn’t told.`}>{open ? 'I’m looking for something else' : 'Set up my own goal'}</Button>
      </div>
    </>
  )
}
