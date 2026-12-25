'use client'

import { useEffect, useRef, useState } from 'react'
import { Avatar, Banner, Button, ButtonLink, ConfirmAction, TestMemberBadge, TextArea, useToast } from '@/components'
import { useIntention, useMyAgent, type Intention, type MyAgent } from '@/features/intentions/api'
import { PageError, PageLoading, Problem, Section, Subpage } from '@/features/intentions/parts'
import { errorMessage } from '@/lib/api/errors'
import { useMe, type Me } from '@/lib/me'
import { useShareGoal, useSharing, type Sharing } from './api'
import { handOver, linkUrl, useShareMenu } from './hand-over'

/** Where a member makes, sends and turns off the link to one goal. */
export function ShareScreen({ id }: { id: string }) {
  const goal = useIntention(id)
  const sharing = useSharing(id)
  const me = useMe()
  const agent = useMyAgent()
  const failed = [goal, sharing].find(query => query.isError && !query.data)
  return (
    <Subpage back={`/intentions/${id}`} backLabel="Back to this goal">
      {failed ? <PageError error={failed.error} onRetry={() => void failed.refetch()} missing={{ title: 'We could not find that goal', link: 'See all your goals', href: '/intentions' }} />
        : !goal.data || !sharing.data || !me.data ? <PageLoading label="Opening sharing" />
          : <Share goal={goal.data} sharing={sharing.data} me={me.data} agent={agent} />}
    </Subpage>
  )
}

type Props = { goal: Intention; sharing: Sharing; me: Me; agent: MyAgent }

function Share({ goal, sharing, me, agent }: Props) {
  const { link } = sharing
  const { save, off } = useShareGoal(goal.id)
  const toast = useToast()
  const menu = useShareMenu()
  const [draft, setDraft] = useState<string>()
  const [confirmed, setConfirmed] = useState(false)
  const typed = draft ?? link?.text ?? sharing.suggested
  const text = typed.trim().replace(/\s+/g, ' ').replace(/[.\s]+$/, '')
  const changed = !!link && text !== link.text
  const heading = useRef<HTMLHeadingElement>(null)
  const code = link?.code
  const before = useRef(code)
  useEffect(() => {
    // The button that was pressed is gone, and the link is now at the top of the page.
    if (before.current !== code) {
      window.scrollTo({ top: 0 })
      heading.current?.focus({ preventScroll: true })
    }
    before.current = code
  }, [code])

  // Anybody who opens the link would find nobody to talk to.
  if (!link && (goal.status !== 'active' || !me.discoverable)) return (
    <>
      <h1 className="display mt-2 text-[2.125rem] sm:text-[2.75rem]">Share this goal</h1>
      {goal.status !== 'active' ? <>
        <p className="mt-4">You can share a goal while your agent is looking for it. {goal.status === 'draft' ? 'Send your agent out first.' : goal.status === 'paused' ? 'Resume this goal first.' : 'This one isn’t running.'}</p>
        <div className="mt-6"><ButtonLink href={`/intentions/${goal.id}`}>Back to this goal</ButtonLink></div>
      </> : <>
        <p className="mt-4">You’re hidden from other agents, so {agent.name} can’t talk to anyone who opens your link. Turn on “Being found” first.</p>
        <div className="mt-6"><ButtonLink href="/settings/discoverability">Open that setting</ButtonLink></div>
      </>}
    </>
  )

  async function pass(code: string) {
    const done = await handOver(code)
    if (done === 'copied') toast({ message: 'Link copied. Paste it wherever you like.' })
    if (done === 'shown') toast({ message: 'Copy the link from this page.', tone: 'problem' })
  }
  const store = () => save.mutate({ text, ...(sharing.dating && { confirm_dating: confirmed || !!link }) }, {
    onSuccess: ({ link: made }) => {
      setDraft(undefined)
      if (link) toast({ message: 'Saved. Your page says this now.' })
      else if (made) void pass(made.code)
    },
  })

  return (
    <>
      <h1 ref={heading} tabIndex={-1} className="display mt-2 text-[2.125rem] outline-none sm:text-[2.75rem]">{link ? 'Your link' : 'Share this goal'}</h1>
      <p className="mt-3">
        {link ? <Totals came={link.came} introduced={link.introduced} />
          : <>Know where to find people for this? Send them a link. They set up the same kind of goal, and their agent talks to {agent.name}.</>}
      </p>
      {link?.paused && <Banner tone="warning" className="mt-5" title="Your link is paused">
        {goal.status !== 'active' ? 'This goal is paused.' : agent.paused ? `${agent.name} is resting.` : 'You’re hidden from other agents.'} People who open the link see that you’ve paused this. It works again as soon as you’re back.
      </Banner>}

      {link && <div className="mt-6 space-y-4 rounded-xl bg-moss-100 p-5 sm:p-7">
        <p className="rounded-md bg-paper px-4 py-3 font-bold select-all [overflow-wrap:anywhere]" aria-label="Your link">{linkUrl(link.code)}</p>
        <Button size="lg" block onClick={() => void pass(link.code)}>{menu ? 'Share link' : 'Copy link'}</Button>
      </div>}

      <Section title="What people see">
        <figure className="rounded-xl bg-paper p-5 shadow-clay ring-1 ring-ink/10 sm:p-7" aria-label="A preview of your page">
          <div className="flex items-end gap-4">
            <Avatar avatar={agent.avatar} accent={agent.accent} size={96} />
            <div className="min-w-0 flex-1 pb-1">
              {me.test_member && <TestMemberBadge className="mb-2" />}
              <p className="display text-[1.375rem] [overflow-wrap:anywhere] sm:text-[1.75rem]">{me.first_name} is looking for {text || '…'}.</p>
            </div>
          </div>
        </figure>
        <TextArea className="mt-5" label={`${me.first_name} is looking for…`} rows={2} maxLength={120} value={typed}
          hint="Anyone with the link can read this. Leave out names, addresses and contact details."
          onChange={event => {
            save.reset()
            setDraft(event.target.value.replace(/\n/g, ' '))
          }} />
        <p className="mt-4 text-[0.9375rem] leading-snug text-bark">
          They also see your first name and {agent.name}. Their own goal starts from these words{sharing.subjects.length > 0 && <>, this goal’s {sharing.subjects.length === 1 ? 'topic' : 'topics'} ({sharing.subjects.join(', ')})</>}{sharing.remote_ok && <> and that you’re open to meeting online</>}. They don’t see your match questions, answers, place, photo or other goals.
        </p>
        {sharing.dating && !link && <label className="mt-5 flex min-h-11 cursor-pointer items-start gap-3 rounded-lg bg-ochre-100 px-4 py-3.5 leading-snug text-[#573a05]">
          <input type="checkbox" className="mt-0.5 size-5 shrink-0 accent-moss-700" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />
          <span><strong className="block">Anyone with this link will know I’m dating</strong>That includes anyone they pass it on to.</span>
        </label>}
        <div className="mt-6 space-y-3">
          {save.error && <Problem>{errorMessage(save.error)}</Problem>}
          {!link ? <Button size="lg" block busy={save.isPending} busyLabel="Creating your link" disabled={!text || (sharing.dating && !confirmed)} onClick={store}
            next={sharing.dating && !confirmed ? 'Tick the box above first.' : menu ? 'Then choose who to send it to. You can turn the link off at any time.' : 'Then it’s copied, so you can paste it. You can turn the link off at any time.'}>Create link</Button>
            : changed && <div className="flex flex-wrap gap-3">
              <Button busy={save.isPending} busyLabel="Saving" disabled={!text} onClick={store}>Save this text</Button>
              <Button variant="quiet" disabled={save.isPending} onClick={() => setDraft(undefined)}>Keep the old text</Button>
            </div>}
        </div>
      </Section>

      {link && <Section title="Stop sharing">
        <ConfirmAction
          trigger={open => <Button variant="secondary" onClick={open} next="Nobody new can use it. Your goal keeps running.">Turn off link</Button>}
          title="Turn off this link?"
          consequence={`Anyone who opens it sees that it doesn’t work. People whose agents already came keep their introductions, and ${agent.name} keeps looking. This link can’t be turned back on, but you can create a new one.`}
          confirmLabel="Turn off link" cancelLabel="Keep it on" danger errorMessage={errorMessage}
          onConfirm={async () => {
            await off.mutateAsync()
            toast({ message: 'Your link is off.' })
          }} />
      </Section>}
    </>
  )
}

function Totals({ came, introduced }: { came: number; introduced: number }) {
  if (!came) return 'Nobody has sent their agent yet. You’ll get an introduction when someone does and you’re a good fit.'
  return `${came === 1 ? '1 person has' : `${came} people have`} sent their agent. ${introduced ? `${introduced === 1 ? '1 was' : `${introduced} were`} a good fit and got an introduction.` : 'No introduction has come from it yet.'}`
}
