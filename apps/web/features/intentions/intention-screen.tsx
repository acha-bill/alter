'use client'

import Link from 'next/link'
import { useQueryClient } from '@tanstack/react-query'
import { useRouter } from 'next/navigation'
import { useState, type ReactNode } from 'react'
import { Banner, Button, ButtonLink, ConfirmAction, ErrorState, Icon, Loading, Skeleton, Tally, useToast } from '@/components'
import { errorMessage, isApiError } from '@/lib/api/errors'
import { DiscoveryList } from '@/features/discoveries/discovery-card'
import { keys } from '@/lib/api/keys'
import { useMe } from '@/lib/me'
import { placeOf } from '@/lib/place'
import { ApproachSummary } from './approach-editor'
import { needsReview } from './approach'
import { changeIntention, isLimit, useChangeIntention, useDisclosurePreview, useIntention, useIntentionHistory, useMyAgent, type Change, type Intention, type MyAgent } from './api'
import { CapacityReached } from './capacity'
import { AgentSays, PageError, PageLoading, Problem, Section, Subpage, useCategory } from './parts'
import { SendInvite } from '@/features/links/send-invite'
import { autonomyWords, isOver, labels, moment, report, retiredLimit, tally, whoSentence } from './words'

export function IntentionScreen({ id }: { id: string }) {
  const intention = useIntention(id)
  const agent = useMyAgent()
  // A deleted draft stays on screen until the list has opened.
  const [leaving, setLeaving] = useState(false)
  return (
    <Subpage back="/intentions" backLabel="All goals">
      {intention.isPending ? (
        <PageLoading label="Loading this goal" />
      ) : !intention.data ? (
        <PageError error={intention.error} onRetry={() => void intention.refetch()} missing={{ title: 'We could not find that goal', link: 'See all your goals', href: '/intentions' }} />
      ) : (
        <>
          {intention.isError && <Banner tone="warning" className="mb-5">This page could not be refreshed, so it may be out of date.</Banner>}
          {intention.data.status === 'draft' || leaving ? <Draft intention={intention.data} agent={agent} onLeaving={() => setLeaving(true)} /> : <Running intention={intention.data} agent={agent} />}
        </>
      )}
    </Subpage>
  )
}

/** Runs a change and shows whatever stands in its way: the plan limit or a failure. */
function useSteps(intention: Intention, agent: MyAgent) {
  const change = useChangeIntention(intention.id)
  const category = useCategory(intention.category)
  const start: Extract<Change, 'activate' | 'resume'> = intention.status === 'draft' ? 'activate' : 'resume'
  const dismiss = () => change.reset()
  let obstacle: ReactNode = null
  if (isLimit(change.error)) obstacle = <CapacityReached id={intention.id} action={start} agent={agent} message={errorMessage(change.error)} limit={isApiError(change.error) ? change.error.allowance?.limit : undefined} onClose={dismiss} />
  // Finishing and cancelling report their own failure inside their dialog.
  else if (change.isError && change.variables !== 'complete' && change.variables !== 'cancel') obstacle = <Problem>{errorMessage(change.error)}</Problem>
  return { change, start, obstacle, category }
}

function Heading({ intention, label }: { intention: Intention; label?: string }) {
  return (
    <header className="mt-2 mb-6">
      {label && <p className="text-bark">{label}</p>}
      <h1 className="display text-[2.125rem] sm:text-[2.875rem]">{intention.objective}</h1>
    </header>
  )
}

function Draft({ intention, agent, onLeaving }: { intention: Intention; agent: MyAgent; onLeaving: () => void }) {
  const queries = useQueryClient()
  const router = useRouter()
  const toast = useToast()
  const { change, obstacle, category } = useSteps(intention, agent)
  const invalid = needsReview(intention)
  const busy = change.isPending
  // A draft made for somebody's link goes to their agent first.
  const to = intention.invite?.state === 'saved' ? intention.invite.first_name : undefined
  return (
    <>
      <Heading intention={intention} label={category?.label} />
      <AgentSays agent={agent} figure>{to ? `Here’s what I’ll take to ${to}’s agent. Check the details before you send me. I haven’t contacted anyone yet.` : 'Here’s what I understood. Check the details before you send me out. I haven’t contacted anyone yet.'}</AgentSays>
      <Section title="Who I will look for" className="mt-6" action={<EditLink id={intention.id}>Change this</EditLink>}><Criteria intention={intention} agent={agent} /></Section>
      <Section title="Matching criteria" action={<Link href={`/intentions/new?draft=${intention.id}`} className="link inline-flex min-h-11 items-center font-bold">{intention.match_questions?.length ? 'Edit criteria' : 'Add a match question'}</Link>}>
        {intention.match_questions?.length ? <ApproachSummary value={intention} /> : <p>I’ll use your goal without extra match questions.</p>}
      </Section>
      <MayShare category={intention.category} />
      <Section title="What happens next">
        <ol className="relative space-y-5 before:absolute before:top-3 before:bottom-3 before:left-[0.9375rem] before:border-l-2 before:border-dashed before:border-clay-400">
          {[
            ...(to ? [[`I talk to ${to}’s agent`, `We compare what you’re both looking for. If you’re a good fit, you both get an introduction. If not, I tell you, but I don’t say why.`]] : []),
            [to ? 'I look for other people too' : 'I go out and compare', 'I look at people who chose to be found and are open to this. Most will not fit, and they never hear that I looked.'],
            ['I check what’s missing', 'I can bring up a match question if you allow a follow-up. Your answers and preferences stay private.'],
            ['I bring them to you', 'They appear in Discoveries with my reasons and what I do not know. You decide. A chat opens only if both of you say yes.'],
          ].map(([title, text], index) => (
            <li key={title} className="relative flex gap-4">
              <span aria-hidden="true" className="display z-1 grid size-8 shrink-0 place-items-center rounded-full bg-clay-500 text-[1.0625rem] text-paper">{index + 1}</span>
              <p className="pt-0.5"><strong className="block">{title}</strong><span className="text-bark">{text}</span></p>
            </li>
          ))}
        </ol>
      </Section>
      <div className="mt-10 space-y-5 rounded-xl bg-moss-100 p-5 sm:p-7">
        {obstacle}
        {invalid && <Problem>Check your match questions before starting.</Problem>}
        {to ? <SendInvite id={intention.id} name={to} agent={agent} disabled={invalid} /> : <Button
          size="lg"
          block
          busy={busy}
          disabled={invalid}
          busyLabel="Sending your agent out"
          onClick={() => change.mutate('activate', { onSuccess: () => toast({ message: `${agent.name} is on the way out.` }) })}
          next={agent.paused ? `${agent.name} is paused, so this waits until you resume it on the Agent page.` : 'The search starts now. You can pause or cancel it at any time.'}
        >
          Send my agent out
        </Button>}
        <div className="flex flex-wrap justify-center gap-x-3 gap-y-2">
          <ButtonLink variant="quiet" href={`/intentions/${intention.id}/edit`}>Change something first</ButtonLink>
          <ConfirmAction
            trigger={(open) => <Button variant="quiet" onClick={open}>Delete this draft</Button>}
            title="Delete this draft?"
            consequence="What you wrote here is dropped and nothing is searched. Nobody was contacted. You can start a new goal at any time."
            confirmLabel="Delete the draft"
            cancelLabel="Keep it"
            danger
            errorMessage={errorMessage}
            onConfirm={async () => {
              await changeIntention(intention.id, 'cancel')
              onLeaving()
              void queries.invalidateQueries({ queryKey: keys.intentions })
              router.replace('/intentions')
              // The dialog leaves with the page. Closing it first would step back in the history instead.
              await new Promise<never>(() => {})
            }}
          />
        </div>
      </div>
    </>
  )
}

const EditLink = ({ id, children }: { id: string; children: ReactNode }) => <Link href={`/intentions/${id}/edit`} className="link inline-flex min-h-11 items-center font-bold">{children}</Link>

/** The sentence first, then every condition in the member's own words. */
function Criteria({ intention, agent }: { intention: Intention; agent: MyAgent }) {
  const conditions = [
    ['Must have', labels(intention.requirements), 'I leave out anyone who does not meet these. If I cannot tell, I ask.'],
    ['Nice to have', labels(intention.preferences), 'These make someone a better fit. I tell you when one is missing.'],
    ['Leave out', labels(intention.exclusions), 'I never bring you anyone this applies to.'],
  ] as const
  const autonomy = intention.autonomy ?? agent.autonomy
  const { data: me } = useMe()
  return (
    <div className="space-y-5">
      <p className="text-[1.1875rem]">{whoSentence(intention, me && placeOf(me))}</p>
      <dl className="space-y-4">
        {conditions.filter(([, terms]) => terms.length).map(([name, terms, effect]) => (
          <div key={name}>
            <dt className="font-bold">{name}</dt>
            <dd>
              <ul className="my-1.5 flex flex-wrap gap-2">{terms.map((term) => <li key={term} className="rounded-full bg-paper px-3.5 py-1 shadow-clay ring-1 ring-ink/10">{term}</li>)}</ul>
              <p className="text-[0.9375rem] text-bark">{effect}</p>
            </dd>
          </div>
        ))}
        {autonomy && (
          <div>
            <dt className="font-bold">How picky I am: {autonomyWords[autonomy].label.toLowerCase()}</dt>
            <dd className="text-[0.9375rem] text-bark">{autonomyWords[autonomy].effect}</dd>
          </div>
        )}
        <div>
          <dt className="font-bold">How long</dt>
          <dd className="text-[0.9375rem] text-bark">
            {intention.expires_at ? `I stop ${moment(intention.expires_at, new Date())}` : 'I keep looking until you stop me'}
            {intention.recurrence === 'recurring' ? ', and I look for something regular.' : '. This is for one occasion or one person.'}
          </dd>
        </div>
      </dl>
    </div>
  )
}

function MayShare({ category }: { category: string }) {
  const preview = useDisclosurePreview(category)
  return (
    <Section title="What I may share" action={<Link href="/settings/sharing" className="link inline-flex min-h-11 items-center font-bold">Change what I may share</Link>}>
      {preview.isPending ? (
        <Loading label="Loading what may be shared"><Skeleton className="h-24 rounded-lg" /></Loading>
      ) : !preview.data ? (
        <ErrorState className="py-4" title="I could not load what may be shared" error={preview.error} onRetry={() => void preview.refetch()} />
      ) : (
        <div className="space-y-4">
          <p>Someone I introduce you to sees your first name, headline and the place you chose. They see your photo only after you both say yes.</p>
          <Facts open title="I may tell another agent" facts={preview.data.shared} none="Nothing else. I will say so if their agent asks." />
          <Facts title="I ask you before I share" facts={preview.data.asked_first} none="Nothing is set to ask you first." />
          <Facts title="I use it to compare, and never say it" facts={preview.data.used_for_matching} none="Nothing is used this way." />
          <Facts title="I never use or share" facts={preview.data.never} none="Nothing is marked private for this." />
        </div>
      )}
    </Section>
  )
}

function Facts({ title, facts, none, open }: { title: string; facts: readonly string[]; none: string; open?: boolean }) {
  return (
    <details open={open} className="group rounded-lg bg-paper px-4.5 shadow-clay ring-1 ring-ink/10">
      <summary className="flex min-h-13 cursor-pointer list-none items-center justify-between gap-3 py-2 font-bold [&::-webkit-details-marker]:hidden">
        <span>{title} <span className="font-normal text-bark">({facts.length})</span></span>
        <Icon name="forward" size={18} className="shrink-0 rotate-90 transition-transform duration-200 group-open:-rotate-90" />
      </summary>
      {facts.length ? <ul className="list-disc space-y-1 pb-4 pl-5">{facts.map((fact) => <li key={fact}>{fact}</li>)}</ul> : <p className="pb-4 text-bark">{none}</p>}
    </details>
  )
}

function Running({ intention, agent }: { intention: Intention; agent: MyAgent }) {
  const toast = useToast()
  const { change, obstacle, category } = useSteps(intention, agent)
  const over = isOver(intention)
  const active = intention.status === 'active' && !agent.paused
  const running = intention.status === 'active' || intention.status === 'needs_input'
  const done = (message: string) => ({ onSuccess: () => toast({ message }) })
  const numbers = tally([intention])
  return (
    <>
      <Heading intention={intention} label={active ? [category?.label, 'Ongoing search'].filter(Boolean).join(' · ') : category?.label} />
      <AgentSays agent={agent} figure live>
        {report(intention, agent.paused)}
      </AgentSays>
      {intention.status === 'needs_input' && (
        <div className="mt-2 flex flex-wrap gap-3">
          <ButtonLink href={`/intentions/${intention.id}/edit`} next="Your answer changes who I look for.">Change the details</ButtonLink>
          <ButtonLink variant="secondary" href="/agent" next={`Opens your private chat with ${agent.name}.`}>Answer in chat</ButtonLink>
        </div>
      )}
      {obstacle && <div className="mt-5">{obstacle}</div>}
      {numbers.length > 0 && <Tally items={numbers} className="mt-1" />}
      {intention.status === 'paused' && (
        <div className="mt-5">
          <Button busy={change.isPending && change.variables === 'resume'} busyLabel="Resuming" onClick={() => change.mutate('resume', done('Resumed.'))} next={agent.paused ? 'I’ll pick this up when you resume me.' : 'I’ll keep looking with the same details.'}>
            Resume this search
          </Button>
        </div>
      )}
      {intention.invite && !over && <Invited invite={intention.invite} />}
      {(intention.status === 'active' || (intention.shared && !over)) && (
        <Link href={`/intentions/${intention.id}/share`} className="mt-6 flex min-h-16 items-center gap-3 rounded-lg bg-paper px-4 py-3 leading-snug shadow-clay ring-1 ring-ink/10 hover:bg-white">
          <span aria-hidden="true" className="grid size-10 shrink-0 place-items-center rounded-full bg-moss-100 text-moss-800"><Icon name="share" size={20} /></span>
          <span className="min-w-0 flex-1">
            <span className="block font-bold">Share this goal</span>
            <span className="block text-[0.9375rem] text-bark">{intention.shared ? 'Your link is on. Send it again or turn it off.' : `Send people a link, so their agents can come and talk to ${agent.name}.`}</span>
          </span>
          <Icon name="forward" size={18} className="shrink-0 text-bark" />
        </Link>
      )}
      <History id={intention.id} over={over} />
      <Section title={over ? 'Who I looked for' : active ? 'Who I am looking for' : 'Who you asked me to find'}><Criteria intention={intention} agent={agent} /></Section>
      {!!intention.match_questions?.length && <Section title="Matching criteria"><ApproachSummary value={intention} /></Section>}
      {!over && (
        <div className="mt-8 flex flex-col gap-4 sm:flex-row sm:gap-6">
          <ButtonLink variant="secondary" href={`/intentions/${intention.id}/edit`} next="You can change who I look for, where and when.">Change the details</ButtonLink>
          {running && (
            <Button variant="secondary" icon="pause" busy={change.isPending && change.variables === 'pause'} busyLabel="Pausing" onClick={() => change.mutate('pause', done('Paused. Nobody new will be contacted for this.'))} next="I stop contacting anyone new. People I already brought you stay in Discoveries.">
              Pause this search
            </Button>
          )}
        </div>
      )}
      {over ? (
        <div className="mt-10"><ButtonLink href={`/intentions/new?category=${intention.category}`} next="Starts a new one in the same category. This one stays here as a record.">Look for something like this again</ButtonLink></div>
      ) : (
        <Section title="Stop looking">
          <div className="flex flex-col gap-4 sm:flex-row sm:gap-6">
            <ConfirmAction
              trigger={(open) => <Button variant="secondary" icon="check" onClick={open} next="I stop looking and keep it under Finished. For when you found what you wanted.">Mark as done</Button>}
              title="Mark this as done?"
              consequence="I stop looking, and this moves to Finished with everything it found. Your chats and introductions stay as they are. It cannot be restarted, but you can make a new one."
              confirmLabel="Mark as done"
              cancelLabel="Keep looking"
              errorMessage={errorMessage}
              onConfirm={() => change.mutateAsync('complete')}
            />
            <ConfirmAction
              trigger={(open) => <Button variant="secondary" onClick={open} next="I stop looking and keep it under Finished. For when you no longer want this.">Cancel this search</Button>}
              title="Cancel this search?"
              consequence="I stop looking, and this moves to Finished. Chats you already have stay open. It cannot be restarted. If you only want a break, pause it instead."
              confirmLabel="Cancel the search"
              cancelLabel="Keep it"
              danger
              errorMessage={errorMessage}
              onConfirm={() => change.mutateAsync('cancel')}
            />
          </div>
        </Section>
      )}
    </>
  )
}

/** What came of the link this goal answered. The reason for a no is never given. */
function Invited({ invite: { first_name: name, state, discovery_id } }: { invite: NonNullable<Intention['invite']> }) {
  if (state === 'saved') return null
  return (
    <Banner className="mt-5" tone={state === 'introduced' ? 'success' : 'info'}
      title={state === 'talking' ? `I’m going to ${name}’s agent first` : state === 'introduced' ? `You have an introduction to ${name}` : `No introduction to ${name} this time`}
      action={state === 'introduced' && discovery_id && <ButtonLink variant="secondary" href={`/discoveries/${discovery_id}`}>See your introduction to {name}</ButtonLink>}>
      {state === 'talking' ? 'I’ll tell you when we’re done. I look for other people at the same time.' : state === 'introduced' ? 'We talked, and you’re a good fit.' : 'We talked. I’m looking for other people for you.'}
    </Banner>
  )
}

const SHOWN = 6

function History({ id, over }: { id: string; over: boolean }) {
  const history = useIntentionHistory(id)
  const [all, setAll] = useState(false)
  if (history.isPending) return <Section title="Who I found"><Loading label="Loading what happened"><Skeleton className="h-28 rounded-xl" /></Loading></Section>
  if (!history.data) return <Section title="Who I found"><ErrorState className="py-4" error={history.error} onRetry={() => void history.refetch()} /></Section>
  const { discoveries } = history.data
  const events = history.data.events
    .filter(event => event.kind !== 'search_finished' || !retiredLimit(event.text))
    .sort((a, b) => b.seq - a.seq)
  const now = new Date()
  return (
    <>
      <Section title="Who I found">
        {discoveries.length ? <DiscoveryList items={discoveries} heading="h3" /> : <p className="text-bark">{over ? 'Nobody was brought to you for this.' : 'Nobody yet. When someone fits, they appear here and in Discoveries.'}</p>}
      </Section>
      <Section title="What I did">
        {events.length ? (
          <>
            <ol className="ml-1.5 border-l-2 border-dashed border-clay-400">
              {(all ? events : events.slice(0, SHOWN)).map((event) => (
                <li key={event.id} className="relative pb-5 pl-6 last:pb-0">
                  <span aria-hidden="true" className="absolute top-2 -left-[0.4375rem] size-3 rounded-full bg-clay-500 ring-3 ring-cream" />
                  <p className="leading-snug">{event.text}</p>
                  <p className="text-[0.9375rem] text-bark"><time dateTime={event.created_at}>{moment(event.created_at, now).replace(/^\w/, (letter) => letter.toUpperCase())}</time></p>
                </li>
              ))}
            </ol>
            {events.length > SHOWN && <Button variant="quiet" className="mt-3" aria-expanded={all} onClick={() => setAll(!all)}>{all ? 'Show only the latest' : `Show all ${events.length} steps`}</Button>}
          </>
        ) : (
          <p className="text-bark">Nothing has happened yet. Every step is written down here as it happens.</p>
        )}
      </Section>
    </>
  )
}
